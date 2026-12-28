using System.Collections;
using System.CommandLine;
using System.Net;
using System.Net.Sockets;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class PairCommandTests : IDisposable {
    private const string keysBlocked =
        "Pairing cannot start because jobranger cannot open or change {0} (open failed errno=13). "
        + "Make that file and its folder readable and writable, then run jobranger pair again.";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly Hashtable environment;

    public PairCommandTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        environment["JOBRANGER_RELAY_URL"] = $"http://127.0.0.1:{ClosedPort()}";
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Theory]
    [InlineData(typeof(IOException), false)]
    [InlineData(typeof(IOException), true)]
    public async Task ShouldExitWithoutTrace_WhenPairCodeCannotBeWritten(Type failure, bool relayIsDown) {
        if (relayIsDown) {
            int downExit = await RunBrokenAsync(failure, Link.OpenAsync);

            Assert.Equal(
                (CliExitCodes.Failure, "", "pairing.failed relay_unreachable, pairing.failed output_failed"),
                (downExit, console.Errors, CommandFixtures.LoggedFailures(LogDir())));
            return;
        }

        using TestDatabase db = new();
        using FakeRelay relay = new(TimeProvider.System);
        using HttpClient http = relay.Client();
        Link link = RelayLink(db, relay, http);

        int exit = await RunBrokenAsync(failure, (_, _, _, _, _) => Task.FromResult(link));

        Assert.Equal(
            (CliExitCodes.Failure, "", "pairing.failed output_failed", 0),
            (exit, console.Errors, CommandFixtures.LoggedFailures(LogDir()), relay.Handles.Count));
    }

    [Fact]
    public async Task ShouldPrintPermissionFix_WhenKeysFileHasNoPermissions() {
        environment["LANG"] = Locales.English;
        string keysFile = WriteConfigFile(SecretFixtures.FileName, "{}");
        File.SetUnixFileMode(keysFile, UnixFileMode.None);

        int exit = await RunAsync();

        Assert.Equal((CliExitCodes.Failure, CommandFixtures.WithPath(keysBlocked, keysFile)), (exit, console.Output.TrimEnd()));
        Assert.Contains("keys_blocked", LogText(), StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldAdviseUnpair_WhenKeysFileIsNotJson() {
        WriteConfigFile(SecretFixtures.FileName, "not json");

        int exit = await RunAsync();

        Assert.Equal(
            (CliExitCodes.Failure, "The link keys cannot be used. Run jobranger unpair to make new ones."),
            (exit, console.Output.TrimEnd()));
    }

    private Task<int> RunAsync() => RunAsync(Link.OpenAsync);

    private Task<int> RunAsync(LinkCommandRun.LinkOpener openLink) {
        CliServices services = CliServices.Create(TimeProvider.System, console.Console, console.ErrorConsole, environment);
        System.CommandLine.RootCommand root =
            [new PairCommand(services, environment, TimeProvider.System, openLink)];
        return root.Parse([PairCommand.CommandName]).InvokeAsync(null, TestContext.Current.CancellationToken);
    }

    private Task<int> RunBrokenAsync(Type failure, LinkCommandRun.LinkOpener openLink) {
        CliServices services = CliServices.Create(
            TimeProvider.System, CommandFixtures.BrokenConsole(failure), console.ErrorConsole, environment);
        System.CommandLine.RootCommand root =
            [new PairCommand(services, environment, TimeProvider.System, openLink)];
        InvocationConfiguration configuration = new() { Error = console.ErrorConsole.Profile.Out.Writer };
        return root.Parse([PairCommand.CommandName])
            .InvokeAsync(configuration, TestContext.Current.CancellationToken)
            .WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken);
    }

    private Link RelayLink(TestDatabase db, FakeRelay relay, HttpClient http) {
        Credentials credentials = new(
            new Hashtable(), null, new FileSecretStore(temp.File(SecretFixtures.FileName), NullLogger.Instance));
        LinkParts parts = new(new DeviceStore(db.Connection), new RelayApiClient(http, FakeRelay.Address, TimeProvider.System), relay);
        return new Link(credentials, temp.Path, NullLogger.Instance, parts);
    }

    private string LogDir() => Path.Combine(temp.Path, "state", "logs");

    private string WriteConfigFile(string name, string content) {
        string configDir = new Paths(environment).ConfigDir();
        Directory.CreateDirectory(configDir);
        string written = Path.Combine(configDir, name);
        File.WriteAllText(written, content);
        return written;
    }

    private string LogText() =>
        File.ReadAllText(Assert.Single(Directory.GetFiles(LogDir())));

    private static int ClosedPort() {
        using TcpListener listener = new(IPAddress.Loopback, 0);
        listener.Start();
        return ((IPEndPoint)listener.LocalEndpoint).Port;
    }
}
