using System.Collections;
using System.Runtime.Versioning;
using System.Text.Json.Nodes;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Files;
using Jobranger.Cli.Logging;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Http;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class RunCommandTests : IDisposable {
    private const string emptyJson = "{}";
    private const string readingBoth = "Reading NAV, FINN...";
    private const string readingNorwegian = "Leser NAV, FINN...";
    private const string readingFinn = "Reading FINN...";
    private const string couldNotReadFinn = "Could not read FINN.";
    private const string couldNotReadNorwegian = "Kunne ikke lese FINN.";
    private const string secretStoreFailed = "run.secret_store_failed";
    private const string authRefused = "HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\n\r\n";

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly FakeTimeProvider clock = AdFixtures.Clock();
    private readonly FakeApiHandler resend = FakeApiHandler.Json(200, emptyJson);
    private readonly Hashtable environment;
    private readonly Paths paths;

    public RunCommandTests() {
        environment = RunCommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
        RunCommandFixtures.Save(environment, RunCommandFixtures.Config());
    }

    public void Dispose() {
        resend.Dispose();
        console.Dispose();
        temp.Dispose();
    }

    [Theory]
    [InlineData(Locales.English, readingBoth, RunCommandFixtures.CountsEnglish, couldNotReadFinn, true, true, "✓ Sent to the website and to user@example.test")]
    [InlineData(Locales.English, readingBoth, RunCommandFixtures.CountsEnglish, couldNotReadFinn, true, false, "✓ Sent to user@example.test")]
    [InlineData(Locales.English, readingBoth, RunCommandFixtures.CountsEnglish, couldNotReadFinn, false, true, RunCommandFixtures.SavedEnglish)]
    [InlineData(Locales.English, readingBoth, RunCommandFixtures.CountsEnglish, couldNotReadFinn, false, false, null)]
    [InlineData(Locales.Norwegian, readingNorwegian, RunCommandFixtures.CountsNorwegian, couldNotReadNorwegian, true, true, "✓ Sendt til nettsiden og til user@example.test")]
    [InlineData(Locales.Norwegian, readingNorwegian, RunCommandFixtures.CountsNorwegian, couldNotReadNorwegian, true, false, "✓ Sendt til user@example.test")]
    [InlineData(Locales.Norwegian, readingNorwegian, RunCommandFixtures.CountsNorwegian, couldNotReadNorwegian, false, true, RunCommandFixtures.SavedNorwegian)]
    [InlineData(Locales.English, readingBoth, RunCommandFixtures.CountsEnglish, couldNotReadFinn, true, false, "✕ Email not sent: Resend answered 500.", CliExitCodes.Failure, 500)]
    [InlineData(Locales.Norwegian, readingNorwegian, RunCommandFixtures.CountsNorwegian, couldNotReadNorwegian, true, false, "✕ E-post ikke sendt: Resend svarte 500.", CliExitCodes.Failure, 500)]
    [InlineData(Locales.English, readingFinn, RunCommandFixtures.CountsEnglish, couldNotReadFinn, false, true, RunCommandFixtures.SavedEnglish, CliExitCodes.Failure, 200, false)]
    public async Task ShouldPrintOutcomeLine_WhenPassEnds(
        string lang, string reading, string counts, string failed, bool email, bool website, string? outcome,
        int expectedExit = CliExitCodes.Ok, int sendStatus = 200, bool navReads = true) {
        environment["LANG"] = lang;
        RunCommandFixtures.Save(environment, RunCommandFixtures.Config(email ? DeliveryFixtures.ResendEmail : null, website));
        IReadOnlyList<ISource> sources = navReads ? NavOkFinnFails() : [FailingFinn()];
        FakeApiHandler handler = sendStatus == 200 ? resend : FakeApiHandler.Json(sendStatus, emptyJson);

        int exit = await InvokeAsync(Seams(sources, handler));

        string[] expected = outcome is null ? [reading, counts, failed] : [reading, counts, failed, outcome];
        Assert.Equal((expectedExit, RunCommandFixtures.Lines(expected)), (exit, Output()));
    }

    [Theory]
    [InlineData(Locales.English, "Another run is in progress.")]
    [InlineData(Locales.Norwegian, "En annen kjøring pågår allerede.")]
    public async Task ShouldExitZero_WhenAnotherRunHoldsLock(string lang, string line) {
        environment["LANG"] = lang;
        RunCommandFixtures.Save(environment, RunCommandFixtures.Config(DeliveryFixtures.ResendEmail));
        using FileLock? held = FileLock.TryAcquire(paths.RunLockPath(), NullLogger.Instance);

        int exit = await InvokeAsync(Seams([ScriptedSource.Done("nav", RunFixtures.Batch("nav"))], resend));

        Assert.Equal((CliExitCodes.Ok, line, 0), (exit, Output(), resend.Requests.Count));
    }

    [Theory]
    [InlineData(true)]
    [InlineData(false)]
    public async Task ShouldSkipChecks_WhenSecretStoreBreaks(bool breaksOnOpen) {
        RunSeams seams = Seams([], resend) with {
            OpenModel = RunSeams.Production.OpenModel,
            OpenSecrets = (_, _) => breaksOnOpen
                ? throw new SecretStoreUnavailableException("store", FakeSecretStore.FailureReason)
                : Task.FromResult<ISecretStore?>(new FakeSecretStore { IsBroken = true }),
        };

        int exit = await InvokeAsync(seams);

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(RunCommandFixtures.SkipLine, console.Output, StringComparison.Ordinal);
        JsonObject failure = Assert.Single(
            RunCommandFixtures.LogEntries(environment), entry => (string?)entry[LogFields.Event] == secretStoreFailed);
        Assert.Equal(nameof(SecretStoreUnavailableException), (string?)failure[LogFields.ErrorType]);
    }

    [Fact]
    public async Task ShouldNotFollowRedirect_WhenModelAnswers302() {
        await using RawHttpServer target = new(authRefused);
        string redirect = $"HTTP/1.1 302 Found\r\nLocation: {target.Url("/")}\r\nContent-Length: 0\r\n\r\n";
        await using RawHttpServer server = new(redirect);
        RunCommandFixtures.SeedPendingAd(environment, clock);
        RunCommandFixtures.Save(environment, RunCommandFixtures.Config(model: RunCommandFixtures.Ollama(server.Port)));
        RunSeams seams = Seams([], resend) with { OpenModel = RunSeams.Production.OpenModel };

        await ApiClock.RunAsync(clock, InvokeAsync(seams));

        Assert.Equal((true, false), (server.Request.IsCompleted, target.Request.IsCompleted));
    }

    private static ScriptedSource FailingFinn() => new("finn", _ => throw new SourceException("feed failed", null));

    private static IReadOnlyList<ISource> NavOkFinnFails() =>
        [ScriptedSource.Done("nav", RunFixtures.Batch("nav")), FailingFinn()];

    private static RunSeams Seams(IReadOnlyList<ISource> sources, FakeApiHandler handler) => RunSeams.Production with {
        EnabledSources = _ => sources,
        OpenModel = (_, _, _, _, _) => Task.FromResult<IModelClient>(FakeModelClient.Answering(RunFixtures.JavaReply)),
        Transport = DeliveryFixtures.TransportFor(() => handler),
    };

    private string Output() => console.Output.TrimEnd();

    private Task<int> InvokeAsync(RunSeams seams) =>
        RunCommandFixtures.InvokeAsync(environment, console, seams, clock, TestContext.Current.CancellationToken);
}
