using System.Collections;
using System.CommandLine;
using System.Globalization;
using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Files;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;
using Spectre.Console;
using RootCommand = Jobranger.Cli.Commands.RootCommand;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class LogsCommandTests : IDisposable {
    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly FakeTimeProvider clock = AdFixtures.Clock();
    private readonly Hashtable environment;
    private readonly Paths paths;

    public LogsCommandTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldExitWithoutTrace_WhenOutputCannotBeWritten() {
        int exit = await RunAsync(CommandFixtures.BrokenConsole(typeof(IOException)));

        Assert.Equal(
            (CliExitCodes.Failure, string.Empty, "logs.failed output_failed"),
            (exit, console.Errors, CommandFixtures.LoggedFailure(paths)));
    }

    private Task<int> RunAsync(IAnsiConsole? output = null) {
        CliServices services = CliServices.Create(clock, output ?? console.Console, console.ErrorConsole, environment);
        System.CommandLine.RootCommand root = [new LogsCommand(services, environment)];
        InvocationConfiguration configuration = new() { Error = console.ErrorConsole.Profile.Out.Writer };
        return root.Parse([LogsCommand.CommandName]).InvokeAsync(configuration, TestContext.Current.CancellationToken);
    }
}
