using System.Diagnostics;
using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Files;

[UnsupportedOSPlatform("windows")]
public sealed class PrivateFileTests : IDisposable {
    private const UnixFileMode groupReadable = FileModes.OwnerReadWrite | UnixFileMode.GroupRead;

    private static readonly byte[] content = Encoding.UTF8.GetBytes("{\"key\":\"value\"}");

    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldCreateParentDirsWithMode0700_WhenTheyAreMissing() {
        string path = Path.Combine(temp.Path, "nested", "jobranger", "secrets.json");

        PrivateFile.Write(path, content, NullLogger.Instance);

        UnixFileMode[] modes = [
            File.GetUnixFileMode(Path.Combine(temp.Path, "nested")),
            File.GetUnixFileMode(Path.GetDirectoryName(path)!),
        ];
        Assert.Equal([FileModes.OwnerOnlyDir, FileModes.OwnerOnlyDir], modes);
    }

    [Fact]
    public void ShouldRemoveOnlyItsOwnTemps_WhenRemovingStaleTemps() {
        string path = temp.File("secrets.json");
        File.WriteAllText(temp.File(".secrets.json.a1b2c3.tmp"), "partial");
        File.WriteAllText(temp.File(".link.json.a1b2c3.tmp"), "partial");

        PrivateFile.RemoveStaleTemps(path);

        Assert.Equal([".link.json.a1b2c3.tmp"], Directory.GetFileSystemEntries(temp.Path).Select(Path.GetFileName));
    }

    [Theory]
    [InlineData("/dev/null")]
    [InlineData("/")]
    public void ShouldRefuseFile_WhenPathIsNotRegularFile(string path) {
        PrivateFileException refused =
            Assert.Throws<PrivateFileException>(() => PrivateFile.OpenRead(path, NullLogger.Instance));

        Assert.Equal("not a regular file", refused.Reason);
    }

    [Fact(Timeout = 5000)]
    public async Task ShouldRefuseFile_WhenPathIsFifo() {
        string path = temp.File("secrets.json");
        MakeFifo(path);

        PrivateFileException refused = await Assert.ThrowsAsync<PrivateFileException>(() => Task.Run(
            () => PrivateFile.OpenRead(path, NullLogger.Instance), TestContext.Current.CancellationToken));

        Assert.Equal("not a regular file", refused.Reason);
    }

    [Fact]
    public void ShouldTightenModeTo0600_WhenFileIsOpenToGroup() {
        string path = temp.File("secrets.json");
        PrivateFile.Write(path, content, NullLogger.Instance);
        File.SetUnixFileMode(path, groupReadable);

        using (PrivateFile.OpenRead(path, NullLogger.Instance)) {
        }

        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }

    private static void MakeFifo(string path) {
        using Process process = Process.Start("mkfifo", [path]);
        process.WaitForExit();
    }
}
