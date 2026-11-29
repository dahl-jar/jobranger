using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Logging.Testing;

namespace Jobranger.Cli.Tests.Platform;

[UnsupportedOSPlatform("windows")]
public sealed class EditorRunnerTests : IDisposable {
    private const string suffix = ".md";
    private const string input = "old";
    private const int failedExit = 3;
    private const string cleanupFailedLine = @"^edit folder not removed dir=edit-[^/ ]+ error_type=\w+Exception$";

    private readonly TempDir temp = new();
    private readonly string stateDir;

    public EditorRunnerTests() {
        stateDir = temp.File("state");
        Directory.CreateDirectory(stateDir);
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public async Task ShouldOpenPrivateFile_WhenEditorStarts() {
        (UnixFileMode File, UnixFileMode Folder, string Text, string Name) seen = default;
        FakeEditorProcess process = new(file => {
            seen = (
                File.GetUnixFileMode(file),
                File.GetUnixFileMode(Path.GetDirectoryName(file)!),
                File.ReadAllText(file),
                Path.GetFileName(file));
            return 0;
        });

        await Runner(process).EditAsync(input, suffix, TestContext.Current.CancellationToken);

        Assert.Equal((FileModes.OwnerReadWrite, FileModes.OwnerOnlyDir, input, "edit" + suffix), seen);
    }

    [Theory]
    [InlineData(true, 0, "TempFile")]
    [InlineData(false, 0, "TempFile")]
    [InlineData(true, failedExit, "FailedExit")]
    [InlineData(false, failedExit, "FailedExit")]
    public async Task ShouldThrowTempFile_WhenEditedFileIsUnreadable(bool deleted, int exit, string problem) {
        FakeEditorProcess process = new(file => {
            if (deleted) {
                File.Delete(file);
            } else {
                File.WriteAllBytes(file, Utf8Fixtures.WithInvalidByte("a", "b"));
            }
            return exit;
        });

        EditorException error = await Assert.ThrowsAsync<EditorException>(
            () => Runner(process).EditAsync(input, suffix, TestContext.Current.CancellationToken));

        Assert.Equal((Enum.Parse<EditorProblem>(problem), null), (error.Problem, error.EditedText));
    }

    [Fact]
    public async Task ShouldKeepEditedText_WhenEditFolderCannotBeRemoved() {
        FakeEditorProcess process = new(file => {
            File.WriteAllText(file, "new");
            File.SetUnixFileMode(stateDir, EditFixtures.ReadOnlyDir);
            return 0;
        });

        FakeLogger logger = new();
        EditorRunner runner = new(new Hashtable(), stateDir, process, logger);

        string edited = await runner.EditAsync(input, suffix, TestContext.Current.CancellationToken);

        File.SetUnixFileMode(stateDir, FileModes.OwnerOnlyDir);
        Assert.Equal(("new", "edit.cleanup_failed"), (edited, logger.LatestRecord.Id.Name));
        Assert.Matches(cleanupFailedLine, logger.LatestRecord.Message);
    }

    private EditorRunner Runner(IEditorProcess process, IDictionary? environment = null) =>
        new(environment ?? new Hashtable(), stateDir, process, NullLogger.Instance);
}
