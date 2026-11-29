using System.Collections;
using System.ComponentModel;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class ConfigCommandTests : IDisposable {
    private const string show = "show";
    private const string edit = "edit";
    private const string unknownSettingLine = "nope: is not a known setting\n";
    private const string unknownSettingLineNorwegian = "nope: er ikke en kjent innstilling\n";
    private const string kept = "Kept the previous config.\n";
    private const string keptNorwegian = "Beholdt det forrige oppsettet.\n";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly Hashtable environment;
    private readonly Paths paths;
    private readonly string validConfig = EditFixtures.Config(EditFixtures.NoModel);

    public ConfigCommandTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldSaveEditedText_WhenConfigIsValid() {
        EditFixtures.WriteConfig(paths, validConfig);
        string text = "# my comment\n" + validConfig;

        int exit = await RunAsync(EditFixtures.Writes(text), edit);

        Assert.Equal((CliExitCodes.Ok, $"✓ Saved {paths.ConfigPath()}\n"), (exit, console.Output));
        Assert.Equal(text, File.ReadAllText(paths.ConfigPath()));
    }

    [Theory]
    [InlineData(Locales.English, "n", unknownSettingLine, EditFixtures.EditAgain, kept)]
    [InlineData(Locales.English, " NO ", unknownSettingLine, EditFixtures.EditAgain, kept)]
    [InlineData(Locales.Norwegian, "nei", unknownSettingLineNorwegian, EditFixtures.EditAgainNorwegian, keptNorwegian)]
    public async Task ShouldKeepFile_WhenInvalidEditIsDeclined(
        string lang, string answer, string error, string prompt, string keptLine) {
        environment["LANG"] = lang;
        EditFixtures.WriteConfig(paths, validConfig);

        int exit = await RunAsync(EditFixtures.Writes(validConfig + EditFixtures.UnknownSetting), [answer], edit);

        Assert.Equal((CliExitCodes.Ok, error + prompt + keptLine), (exit, console.Output));
        Assert.Equal(validConfig, File.ReadAllText(paths.ConfigPath()));
    }

    [Fact]
    public async Task ShouldPrintRecheckLine_WhenConfigEditChangesPrompt() {
        EditFixtures.WriteSetup(temp, paths, EditFixtures.NoModel);
        EditFixtures.AddAds(paths, 1, EditFixtures.CurrentPrompt(paths).Version);
        string changed = validConfig.Replace("hide_masters: true", "hide_masters: false", StringComparison.Ordinal);

        int exit = await RunAsync(EditFixtures.Writes(changed), edit);

        Assert.Equal(
            (CliExitCodes.Ok, $"✓ Saved {paths.ConfigPath()}\n  Rechecks 1 ad on the next run.\n"),
            (exit, console.Output));
    }

    [Fact]
    public async Task ShouldPrintErrors_WhenConfigIsNotUtf8() {
        EditFixtures.WriteConfig(paths, string.Empty);
        File.WriteAllBytes(paths.ConfigPath(), Utf8Fixtures.WithInvalidByte("a", "b"));
        FakeEditorProcess editor = EditFixtures.Exits(0);

        int exit = await RunAsync(editor, edit);

        Assert.Equal(
            (CliExitCodes.Failure, "config.yaml: is not UTF-8 text\n", "edit.failed config_invalid"),
            (exit, console.Output, CommandFixtures.LoggedFailure(paths)));
        Assert.Empty(editor.Starts);
    }

    [Fact]
    public async Task ShouldPrintWriteFailure_WhenFolderIsReadOnly() {
        EditFixtures.WriteConfig(paths, validConfig);
        FakeEditorProcess editor = new(file => {
            File.WriteAllText(file, "# edited\n" + validConfig);
            File.SetUnixFileMode(paths.ConfigDir(), EditFixtures.ReadOnlyDir);
            return 0;
        });

        int exit = await RunAsync(editor, edit);

        File.SetUnixFileMode(paths.ConfigDir(), FileModes.OwnerOnlyDir);
        Assert.Equal(
            (CliExitCodes.Failure, $"✕ Could not write {paths.ConfigPath()}.\n", "edit.failed save_failed"),
            (exit, console.Output, CommandFixtures.LoggedFailure(paths)));
        Assert.Equal(validConfig, File.ReadAllText(paths.ConfigPath()));
    }

    private Task<int> RunAsync(FakeEditorProcess editor, string subcommand) => RunAsync(editor, [], subcommand);

    private Task<int> RunAsync(FakeEditorProcess editor, string?[] answers, string subcommand) {
        ConfigCommand command = new(
            EditFixtures.Services(environment, console), EditFixtures.EditServices(environment, editor, answers));
        return EditFixtures.InvokeAsync(command, console, ConfigCommand.CommandName, subcommand);
    }
}
