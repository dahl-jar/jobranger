using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class ContextCommandTests : IDisposable {
    private const string list = "list";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly Hashtable environment;
    private readonly Paths paths;

    public ContextCommandTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldPrintErrors_WhenContextFileIsBroken() {
        Directory.CreateDirectory(paths.ConfigDir());
        File.WriteAllText(paths.ContextPath(), EditFixtures.BrokenContext);

        int exit = await RunAsync();

        Assert.Equal(
            (CliExitCodes.Failure, EditFixtures.BrokenContextLine, "settings.read_failed config_invalid"),
            (exit, console.Output, CommandFixtures.LoggedFailure(paths)));
    }

    private Task<int> RunAsync() {
        ContextCommand command = new(EditFixtures.Services(environment, console), environment);
        return EditFixtures.InvokeAsync(command, console, ContextCommand.CommandName, list);
    }
}
