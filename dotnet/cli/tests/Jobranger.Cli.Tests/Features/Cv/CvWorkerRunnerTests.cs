using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Features.Cv;
using Jobranger.Cli.Files;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Features.Cv;

[UnsupportedOSPlatform("windows")]
public sealed class CvWorkerRunnerTests : IDisposable {
    private const string shell = "/bin/sh";
    private const string runScript = "-c";
    private const string pdf = CvWorker.PdfSuffix;
    private const string systemRoot = "SYSTEMROOT";
    private const int staleSeconds = 61;

    private static readonly TimeSpan longDeadline = TimeSpan.FromSeconds(20);

    private readonly TempDir temp = new();

    public void Dispose() {
        foreach (string leftover in Directory.EnumerateDirectories(temp.Path, "*", SearchOption.AllDirectories)) {
            File.SetUnixFileMode(leftover, FileModes.OwnerOnlyDir);
        }
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldDropOtherVariables_WhenStartingWorker() {
        FakeChildProcessRunner runner = new(CvFixtures.ValidReply);
        CvWorkerRunner worker = CvFixtures.Runner(runner, shell, [], temp.Path, longDeadline, new Hashtable {
            [systemRoot] = "C:/Windows",
            ["JOBRANGER_SENTINEL"] = "secret",
            ["HOME"] = temp.Path,
        });

        await worker.ExtractAsync(pdf, ReadOnlyMemory<byte>.Empty, Token());

        IReadOnlyDictionary<string, string> environment = runner.Requests.Single().Environment;
        Assert.True(!environment.ContainsKey("HOME") && !environment.ContainsKey("JOBRANGER_SENTINEL") && environment.ContainsKey(systemRoot),
            string.Join(',', environment.Keys));
    }

    [Fact]
    public async Task ShouldDenyWrites_WhenWorkerWritesInItsDirectory() {
        Assert.SkipWhen(Environment.UserName == "root", "root ignores directory modes");
        CvWorkerRunner worker = Shell("if mkdir leaked 2>/dev/null; then echo '{\"text\":\"written\"}'; else echo '{\"text\":\"denied\"}'; fi");

        string text = await worker.ExtractAsync(pdf, ReadOnlyMemory<byte>.Empty, Token());

        Assert.Equal("denied", text);
    }

    [Fact]
    public async Task ShouldKeepLinkTargetMode_WhenStaleWorkdirIsSymlink() {
        string target = Directory.CreateDirectory(temp.File("target")).FullName;
        File.SetUnixFileMode(target, FileModes.SharedDir);
        string link = Path.Combine(Directory.CreateDirectory(CvFixtures.WorkdirParent(temp.Path)).FullName,
            CvWorkerRunner.WorkdirPrefix + "link");
        Directory.CreateSymbolicLink(link, target);
        Directory.SetLastWriteTimeUtc(target, DateTime.UtcNow.AddSeconds(-staleSeconds));
        File.SetLastWriteTimeUtc(link, DateTime.UtcNow.AddSeconds(-staleSeconds));
        CvWorkerRunner worker = CvFixtures.Runner(new FakeChildProcessRunner(CvFixtures.ValidReply), shell, [], temp.Path, longDeadline);

        await worker.ExtractAsync(pdf, ReadOnlyMemory<byte>.Empty, Token());

        Assert.Equal(FileModes.SharedDir, File.GetUnixFileMode(target));
    }

    [Fact]
    public async Task ShouldSkipWorkdirParent_WhenOtherUserOwnsIt() {
        uint otherUser = UnixFiles.EffectiveUserId() + 1;
        string foreign = Directory.CreateDirectory(temp.File(CvWorkerRunner.WorkdirPrefix + otherUser)).FullName;
        string leftover = await StaleWorkdirAsync(foreign, staleSeconds);
        CvWorkerRunner worker = CvFixtures.Runner(
            new FakeChildProcessRunner(CvFixtures.ValidReply), shell, [], temp.Path, longDeadline, userId: otherUser);

        await worker.ExtractAsync(pdf, ReadOnlyMemory<byte>.Empty, Token());

        Assert.True(Directory.Exists(leftover), "stale workdir in a foreign parent was removed");
    }

    [Fact]
    public async Task ShouldSkipWorkdirParent_WhenParentIsSymlink() {
        string elsewhere = Directory.CreateDirectory(temp.File("elsewhere")).FullName;
        string leftover = await StaleWorkdirAsync(elsewhere, staleSeconds);
        Directory.CreateSymbolicLink(CvFixtures.WorkdirParent(temp.Path), elsewhere);
        CvWorkerRunner worker = CvFixtures.Runner(new FakeChildProcessRunner(CvFixtures.ValidReply), shell, [], temp.Path, longDeadline);

        await worker.ExtractAsync(pdf, ReadOnlyMemory<byte>.Empty, Token());

        Assert.True(Directory.Exists(leftover), "stale workdir behind a linked parent was removed");
    }

    private static CancellationToken Token() => TestContext.Current.CancellationToken;

    private static async Task<string> StaleWorkdirAsync(string parent, int ageSeconds) {
        string leftover = Directory.CreateDirectory(Path.Combine(parent, CvWorkerRunner.WorkdirPrefix + "killed")).FullName;
        await File.WriteAllTextAsync(Path.Combine(leftover, "leaked.bin"), "x", Token());
        File.SetUnixFileMode(leftover, UnixFileMode.UserRead | UnixFileMode.UserExecute);
        Directory.SetLastWriteTimeUtc(leftover, DateTime.UtcNow.AddSeconds(-ageSeconds));
        return leftover;
    }

    private CvWorkerRunner Shell(string script, TimeSpan? deadline = null) =>
        CvFixtures.Runner(new ChildProcessRunner(), shell, [runScript, script], temp.Path, deadline ?? longDeadline);
}
