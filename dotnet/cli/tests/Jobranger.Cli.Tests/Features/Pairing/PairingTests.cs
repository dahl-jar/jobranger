using System.Collections;
using System.Net;
using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Jobranger.Messaging.Channels;
using Jobranger.Messaging.Limits;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Logging.Testing;
using Microsoft.Extensions.Time.Testing;
using NSec.Cryptography;
using Spectre.Console;
using LinkEntry = Jobranger.Cli.Features.Link.Link;
using PairingEntry = Jobranger.Cli.Features.Pairing.Pairing;
using SessionsEntry = Jobranger.Cli.Features.Sessions.Sessions;
using Status = Jobranger.Messaging.Runs.Status;

namespace Jobranger.Cli.Tests.Features.Pairing;

[UnsupportedOSPlatform("windows")]
public sealed class PairingTests : IAsyncDisposable {
    private const string stateDirVariable = "JOBRANGER_STATE_DIR";
    private const string yes = "y";
    private const string machine = "build-host";

    private static readonly DateTimeOffset now = DeviceFixtures.PairedAt;
    private static readonly TimeSpan confirmTimeout = TimeSpan.FromSeconds(MessageLimits.PairConfirmTimeoutSeconds);
    private static readonly ServiceUrls urls = new(new Uri("https://site.example.test"), FakeRelay.Address);

    private readonly TempDir temp = new();
    private readonly TestDatabase db = new();
    private readonly FakeTimeProvider time = new(now);
    private readonly FakeRelay relay;
    private readonly HttpClient http;
    private readonly LinkEntry link;
    private readonly Paths paths;
    private readonly FakeTerminal terminal = new();
    private readonly StringWriter output = new();
    private readonly FakeBrowserPeer browser = new();
    private readonly FakeLogger logger = new();

    public PairingTests() {
        relay = new FakeRelay(time);
        http = relay.Client();
        Credentials credentials = new(
            new Hashtable(), null, new FileSecretStore(temp.File(SecretFixtures.FileName), NullLogger.Instance));
        LinkParts parts = new(new DeviceStore(db.Connection), new RelayApiClient(http, FakeRelay.Address, new FakeTimeProvider()), relay);
        link = new LinkEntry(credentials, temp.Path, NullLogger.Instance, parts);
        paths = new Paths(new Hashtable { [stateDirVariable] = temp.Path });
    }

    private string[] Lines => output.ToString().Split(Environment.NewLine, StringSplitOptions.RemoveEmptyEntries);

    public async ValueTask DisposeAsync() {
        terminal.Dispose();
        browser.Dispose();
        await link.DisposeAsync();
        http.Dispose();
        relay.Dispose();
        output.Dispose();
        db.Dispose();
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldSendAbort_WhenUserAnswersNo() {
        Task<int> run = StartAsync();
        await RevealedAsync(browser);
        await terminal.AskedAsync();

        terminal.Answer("n");

        Assert.Equal(
            (CliExitCodes.Failure, "abort", 0, "Not paired."),
            (await Finished(run), Steps(), link.Devices().Count, Lines[^1]));
    }

    [Fact]
    public async Task ShouldAbortBoth_WhenSecondUnpairedCommitArrives() {
        Task<int> run = StartAsync();
        await OfferedAsync(browser);
        using FakeBrowserPeer second = new();

        relay.Hello(second.Sid, second.Commit(Tag()));

        Assert.Equal(
            (CliExitCodes.Failure, $"{second.Sid}:abort {browser.Sid}:abort"),
            (await Finished(run), string.Join(' ', relay.SentSoFar().Select(sent => $"{sent.Sid}:{FakeRelay.Step(sent)}"))));
    }

    [Fact]
    public async Task ShouldIgnoreCommit_WhenPairTagDiffers() {
        Task<int> run = StartAsync();
        await ConnectedAsync();
        using FakeBrowserPeer stranger = new();
        relay.Hello(stranger.Sid, stranger.Commit(SessionsEntry.PairTag("ZZZZ-ZZZZ", new ChannelId(relay.Channel))));

        await PairAsync(browser);

        Assert.Equal((CliExitCodes.Ok, 1), (await Finished(run), link.Devices().Count));
    }

    [Fact]
    public async Task ShouldEndPairing_WhenBrowserDataArrivesBeforeTerminalYes() {
        Task<int> run = StartAsync();
        await RevealedAsync(browser);
        relay.Hello(browser.Sid, browser.Confirm());
        (long seq, string ciphertext) = browser.Seal("{}");

        relay.Data(browser.Sid, seq, ciphertext);

        Assert.Equal((CliExitCodes.Failure, "abort"), (await Finished(run), Steps()));
    }

    [Fact]
    public async Task ShouldEndPairing_WhenWebsiteConfirmMissesConfirmTimeout() {
        Task<int> run = StartAsync();
        await RevealedAsync(browser);
        await terminal.AskedAsync();
        terminal.Answer(yes);
        await ConfirmReadAsync();

        time.Advance(confirmTimeout);

        Assert.Equal((CliExitCodes.Failure, "abort"), (await Finished(run), Steps()));
    }

    [Fact]
    public async Task ShouldEndPairing_WhenTerminalAnswerMissesConfirmTimeout() {
        Task<int> run = StartAsync();
        await RevealedAsync(browser);
        relay.Hello(browser.Sid, browser.Confirm());
        await ConfirmReadAsync();
        await terminal.AskedAsync();

        time.Advance(confirmTimeout);

        Assert.Equal((CliExitCodes.Failure, "abort", 0), (await Finished(run), Steps(), link.Devices().Count));
    }

    [Fact]
    public async Task ShouldPrintExpired_WhenCodeExpiresBeforeAnyBrowser() {
        Task<int> run = StartAsync();
        await ConnectedAsync();

        time.Advance(TimeSpan.FromMinutes(10));

        Assert.Equal((CliExitCodes.Failure, "The code expired. Run jobranger pair again."), (await Finished(run), Lines[^1]));
    }

    [Fact]
    public async Task ShouldPrintExpired_WhenFramesAreQueuedPastCodeExpiry() {
        relay.CodeLifetime = TimeSpan.Zero;
        using FakeBrowserPeer probe = new();
        relay.Hello(probe.Sid, probe.Reveal());
        relay.Hello(probe.Sid, probe.Reveal());

        int exit = await Finished(StartAsync());

        Assert.Equal((CliExitCodes.Failure, "", "The code expired. Run jobranger pair again."), (exit, Steps(), Lines[^1]));
    }

    [Fact]
    public async Task ShouldRefuseSecondPair_WhenLockIsHeld() {
        using FileLock held = FileLock.TryAcquire(paths.PairLockPath(), NullLogger.Instance)!;

        int exit = await Finished(StartAsync());

        Assert.Equal(
            (CliExitCodes.Failure, "Pairing is already running in another terminal.", 0),
            (exit, Lines[^1], relay.Routes.Count));
    }

    [Theory]
    [InlineData("Firefox\u001b[2J on\u202e macOS", "Firefox2J on macOS wants to pair.", "Firefox2J on macOS")]
    [InlineData("\u001b\u202e", "A browser wants to pair.", "a browser")]
    public async Task ShouldShowCleanName_WhenBrowserNameHasControlCharacters(string agent, string line, string stored) {
        using FakeBrowserPeer named = new(
            Key.Create(KeyAgreementAlgorithm.X25519),
            Key.Create(KeyAgreementAlgorithm.X25519),
            new byte[16],
            new byte[16],
            agent);
        Task<int> run = StartAsync();

        await PairAsync(named);

        await Finished(run);
        Assert.Equal((line, stored), (Lines[5], Assert.Single(link.Devices()).Name));
    }

    [Theory]
    [InlineData("\u001b]0;spoof\u0007", "unknown")]
    [InlineData("rate_limited", "rate_limited")]
    public async Task ShouldLogKnownReasonOnly_WhenHubRefusesFrame(string reason, string logged) {
        relay.SendFailure = new HubRefusedException(reason);
        Task<int> run = StartAsync();
        await ConnectedAsync();

        relay.Hello(browser.Sid, browser.Commit(Tag()));

        Assert.Equal(
            (CliExitCodes.Failure, "Pairing failed. Run jobranger pair again.", false,
                $"relay hub refused a pairing frame error_type={logged}"),
            (await Finished(run), Lines[^1], output.ToString().Contains('\u001b', StringComparison.Ordinal),
                logger.LatestRecord.Message));
    }

    private Task<int> StartAsync(
        IMessages? messages = null,
        string hostName = machine,
        IAnsiConsole? console = null,
        CancellationToken? cancellationToken = null) {
        PairingEntry pairing = new(
            link, messages ?? new EnglishMessages(), urls, paths, hostName, time, logger);
        return pairing.RunAsync(
            console ?? Console(output, AnsiSupport.No), terminal.Ask, cancellationToken ?? TestContext.Current.CancellationToken);
    }

    private static IAnsiConsole Console(StringWriter writer, AnsiSupport ansi) =>
        AnsiConsole.Create(new AnsiConsoleSettings {
            Ansi = ansi,
            ColorSystem = ColorSystemSupport.Standard,
            Interactive = InteractionSupport.No,
            Out = new AnsiConsoleOutput(writer),
            EnvironmentVariables = [],
        });

    private static Task<int> Finished(Task<int> run) => run.WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken);

    private string Steps() =>
        string.Join(' ', relay.SentSoFar().Select(sent => sent.Kind == "data" ? "data" : FakeRelay.Step(sent)));

    private byte[] Tag() => SessionsEntry.PairTag(FakeRelay.Code, new ChannelId(relay.Channel));

    private Task ConnectedAsync() => TestWaits.UntilAsync(() => relay.Handles.Count > 0);

    private async Task ConfirmReadAsync() {
        using FakeBrowserPeer probe = new();
        relay.Hello(probe.Sid, probe.Reveal());
        Assert.Equal("unknown_session", FakeRelay.Step(await relay.NextFromCliAsync()));
    }

    private Task OfferedAsync(FakeBrowserPeer peer) => OfferedAsync(peer, Tag());

    private async Task OfferedAsync(FakeBrowserPeer peer, byte[]? pairTag) {
        await ConnectedAsync();
        relay.Hello(peer.Sid, peer.Commit(pairTag));
        peer.ReadOffer((await relay.NextFromCliAsync()).Ciphertext);
    }

    private async Task RevealAsync(FakeBrowserPeer peer) {
        relay.Hello(peer.Sid, peer.Reveal());
        Assert.True(peer.AcceptsCliConfirm((await relay.NextFromCliAsync()).Ciphertext));
    }

    private async Task RevealedAsync(FakeBrowserPeer peer) {
        await OfferedAsync(peer);
        await RevealAsync(peer);
    }

    private async Task PairAsync(FakeBrowserPeer peer) {
        await RevealedAsync(peer);
        relay.Hello(peer.Sid, peer.Confirm());
        await terminal.AskedAsync();
        terminal.Answer(yes);
    }
}
