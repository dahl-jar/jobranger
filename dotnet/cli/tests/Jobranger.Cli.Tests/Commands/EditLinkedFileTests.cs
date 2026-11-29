using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class EditLinkedFileTests : IDisposable {
    private const string edited = "new text\n";
    private const string targetName = "dotfile";
    private const string missingTarget = "missing/dotfile";
    private const string guidanceCommand = "guidance";
    private const string configCommand = "config";
    private const string aboutCommand = "about";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly Hashtable environment;
    private readonly Paths paths;

    public EditLinkedFileTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
        Directory.CreateDirectory(paths.ConfigDir());
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Theory]
    [InlineData(guidanceCommand)]
    [InlineData(configCommand)]
    [InlineData(aboutCommand)]
    public async Task ShouldWriteLinkTarget_WhenGuidanceIsLink(string command) {
        string folder = temp.File("dotfiles");
        Directory.CreateDirectory(folder);
        File.SetUnixFileMode(folder, FileModes.SharedDir);
        string target = Path.Combine(folder, targetName);
        string configText = EditFixtures.Config(EditFixtures.NoModel);
        (string link, string initial, string written) = command switch {
            configCommand => (paths.ConfigPath(), configText, "# my comment\n" + configText),
            aboutCommand => (paths.ContextPath(), "about: old\ndocs: []\n", edited),
            _ => (paths.GuidancePath(), "old\n", edited),
        };
        Func<FakeEditorProcess, Task<int>> run = command switch {
            configCommand => RunConfigAsync,
            aboutCommand => RunAboutAsync,
            _ => RunGuidanceEditAsync,
        };
        File.WriteAllText(target, initial);
        File.CreateSymbolicLink(link, target);

        int exit = await run(EditFixtures.Writes(written));

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(written.Trim(), File.ReadAllText(target), StringComparison.Ordinal);
        if (command == guidanceCommand) {
            await RunGuidanceAsync(EditFixtures.Exits(0), GuidanceResetCommand.CommandName);
            Assert.Empty(File.ReadAllText(target));
        }

        Assert.Equal(
            (true, FileModes.SharedDir),
            (new FileInfo(link).LinkTarget is not null, File.GetUnixFileMode(folder)));
    }

    [Fact]
    public async Task ShouldPrintWriteFailure_WhenAboutLinkFolderIsMissing() {
        File.CreateSymbolicLink(paths.ContextPath(), temp.File(missingTarget));

        int exit = await RunAboutAsync(EditFixtures.Writes(edited));

        Assert.Equal((CliExitCodes.Failure, $"✕ Could not write {paths.ContextPath()}.\n"), (exit, console.Output));
        Assert.NotNull(new FileInfo(paths.ContextPath()).LinkTarget);
    }

    [Fact]
    public async Task ShouldPrintWriteFailure_WhenResetLinkFolderIsMissing() {
        File.CreateSymbolicLink(paths.GuidancePath(), temp.File(missingTarget));

        int exit = await RunGuidanceAsync(EditFixtures.Exits(0), GuidanceResetCommand.CommandName);

        Assert.Equal((CliExitCodes.Failure, $"✕ Could not write {paths.GuidancePath()}.\n"), (exit, console.Output));
        Assert.NotNull(new FileInfo(paths.GuidancePath()).LinkTarget);
    }

    private Task<int> RunGuidanceAsync(FakeEditorProcess editor, string subcommand) {
        GuidanceCommand command = new(
            EditFixtures.Services(environment, console), EditFixtures.EditServices(environment, editor));
        return EditFixtures.InvokeAsync(command, console, GuidanceCommand.CommandName, subcommand);
    }

    private Task<int> RunGuidanceEditAsync(FakeEditorProcess editor) =>
        RunGuidanceAsync(editor, GuidanceEditCommand.CommandName);

    private Task<int> RunAboutAsync(FakeEditorProcess editor) {
        AboutCommand command = new(
            EditFixtures.Services(environment, console), EditFixtures.EditServices(environment, editor));
        return EditFixtures.InvokeAsync(command, console, AboutCommand.CommandName, AboutEditCommand.CommandName);
    }

    private Task<int> RunConfigAsync(FakeEditorProcess editor) {
        ConfigCommand command = new(
            EditFixtures.Services(environment, console), EditFixtures.EditServices(environment, editor));
        return EditFixtures.InvokeAsync(command, console, ConfigCommand.CommandName, ConfigEditCommand.CommandName);
    }
}
