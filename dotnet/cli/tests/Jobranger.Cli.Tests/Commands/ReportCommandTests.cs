using System.Collections;
using System.CommandLine;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Ads;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Files;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;
using Spectre.Console;
using AdsEntry = Jobranger.Cli.Features.Ads.Ads;
using LinkEntry = Jobranger.Cli.Features.Link.Link;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;
using RootCommand = Jobranger.Cli.Commands.RootCommand;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class ReportCommandTests : IDisposable {
    private const string juniorLabel = "junior";
    private const string seniorLabel = "senior";
    private const string noMatches = "No matches yet. Start a run with: jobranger run\n";
    private const string strongLine = "  Strong fit    Software Developer     Org One AS        Bergen      12 Oct";
    private const string englishReport =
        "Apply this week\n"
        + "  Strong fit    Software Developer     Org One AS        Bergen      12 Oct\n"
        + "\n"
        + "New today\n"
        + "  Partial fit   Backend Developer      Org Two AS        Oslo        no date\n"
        + "\n"
        + "1 hidden: 1 senior\n";
    private const string norwegianReport =
        "Søk denne uken\n"
        + "  Passer godt   Software Developer     Org One AS        Bergen      12. okt\n"
        + "\n"
        + "Nye i dag\n"
        + "  Passer delvis Backend Developer      Org Two AS        Oslo        ingen dato\n"
        + "\n"
        + "1 skjult: 1 senior\n";
    private const string listedCase = "listed";
    private const string earlierRunCase = "earlier-run";
    private const string closedCase = "closed";
    private const string appliedCase = "applied";
    private const string oldVersionCase = "old-version";
    private const int testTimeoutMs = 10_000;

    private static readonly Ad strongAd = AdFixtures.Numbered(1) with {
        Title = "Software Developer",
        DisplayTitle = "Software Developer",
        Company = "Org One AS",
        Location = "Bergen",
        Deadline = "2026-10-12",
        Url = "https://jobs.example.test/ad/1",
    };

    private static readonly Ad partialAd = AdFixtures.Numbered(2) with {
        Title = "Backend Developer",
        DisplayTitle = "Backend Developer",
        Company = "Org Two AS",
        Location = "Oslo",
        Url = "https://jobs.example.test/ad/2",
    };

    private static readonly Ad seniorAd = AdFixtures.Numbered(3) with {
        Title = "Senior Developer",
        DisplayTitle = "Senior Developer",
        Company = "Org Three AS",
        Location = "Bergen",
        Url = "https://jobs.example.test/ad/3",
    };

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly FakeTimeProvider clock = AdFixtures.Clock();
    private readonly Hashtable environment;
    private readonly Paths paths;

    public ReportCommandTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Theory]
    [InlineData(Locales.English, englishReport)]
    [InlineData(Locales.Norwegian, norwegianReport)]
    public async Task ShouldPrintReport_WhenMatchesExist(string lang, string report) {
        environment["LANG"] = lang;
        string version = SaveConfig();
        AddAd(strongAd, juniorLabel, Fit.Strong, version);
        AddAd(partialAd, juniorLabel, Fit.Stretch, version);
        AddAd(seniorAd, seniorLabel, Fit.Strong, version);
        StartRun();

        int exit = await RunAsync();

        Assert.Equal((CliExitCodes.Ok, report), (exit, console.Output));
    }

    [Theory]
    [InlineData(listedCase)]
    [InlineData(earlierRunCase)]
    [InlineData(closedCase)]
    [InlineData(appliedCase)]
    [InlineData(oldVersionCase)]
    public async Task ShouldListReportedAd_WhenLastRunReportedIt(string scenario) {
        string version = SaveConfig();
        AddAd(strongAd, juniorLabel, Fit.Strong, scenario == oldVersionCase ? AdFixtures.OutdatedVersion : version);
        StartRun();
        WithStore((store, connection) => {
            store.MarkReported([strongAd.Id], scenario == earlierRunCase ? AdFixtures.Now.AddDays(-1) : AdFixtures.Now.AddMinutes(1));
            if (scenario == closedCase) {
                store.SetActive(strongAd.Id, false);
            }

            if (scenario == appliedCase) {
                AdActionRows.Add(connection, strongAd.Id, AdActionRows.Applied);
            }
        });

        await RunAsync();

        if (scenario == listedCase) {
            Assert.Contains(strongLine, console.Output, StringComparison.Ordinal);
        } else {
            Assert.Equal(noMatches, console.Output);
        }
    }

    [Theory(Timeout = testTimeoutMs)]
    [InlineData("abc", "report.failed", "report")]
    [InlineData("99999999999999", "report.failed", "report")]
    [InlineData("-1", "report.failed", "report")]
    [InlineData("abc", "devices.failed", "devices", "list")]
    [InlineData("abc", "pairing.failed", "pair")]
    public async Task ShouldPrintDatabaseUnreadable_WhenSchemaVersionIsNotNumber(
        string version, string failedEvent, params string[] args) {
        using (SqliteConnection database = Database.Open(paths.DbPath(), NullLogger.Instance)) {
            new StateStore(database).Set(StateStore.SchemaVersionKey, version);
        }

        int exit = await RunCommandAsync(args, TestContext.Current.CancellationToken);

        Assert.Equal(
            (CliExitCodes.Failure, CommandFixtures.WithPath(CommandFixtures.DatabaseUnreadable, paths.DbPath()), $"{failedEvent} database_unreadable"),
            (exit, console.Output, CommandFixtures.LoggedFailure(paths)));
    }

    [Theory]
    [InlineData(typeof(IOException))]
    [InlineData(typeof(UnauthorizedAccessException))]
    public async Task ShouldExitWithoutTrace_WhenOutputCannotBeWritten(Type failure) {
        int exit = await RunAsync(CommandFixtures.BrokenConsole(failure));

        Assert.Equal(
            (CliExitCodes.Failure, string.Empty, "report.failed output_failed"),
            (exit, console.Errors, CommandFixtures.LoggedFailure(paths)));
    }

    [Fact]
    public async Task ShouldExitWithoutTrace_WhenFailureLineCannotBeWritten() {
        StartRun();

        int exit = await RunAsync(CommandFixtures.BrokenConsole(typeof(IOException)));

        Assert.Equal(
            (CliExitCodes.Failure, string.Empty, "report.failed output_failed"),
            (exit, console.Errors, CommandFixtures.LoggedFailure(paths)));
    }

    private string SaveConfig() {
        AppConfig config = RunFixtures.Config(MatchingFixtures.TestData("profile_user.yaml"));
        ConfigFile.Save(paths.ConfigPath(), config, temp.Path, NullLogger.Instance);
        return PromptSetup.Load(config, paths).Version;
    }

    private void AddAd(Ad ad, string label, string status, string version, TimeProvider? seenAt = null, double? years = null) {
        using SqliteConnection connection = Database.Open(paths.DbPath(), NullLogger.Instance);
        new AdStore(connection, seenAt ?? clock).Upsert(ad);
        Match match = MatchingFixtures.StrongMatch with { Status = status, RequiredExperienceYears = years, Version = version };
        StoredClassification classification = AdFixtures.Classification with {
            Label = label,
            DisplayTitle = ad.DisplayTitle,
            Assessment = MatchingEntry.EncodeMatch(match, []),
        };
        new AdsEntry(connection, clock).SetClassification(ad.Id, classification, version);
    }

    private void WithStore(Action<AdStore, SqliteConnection> change) {
        using SqliteConnection connection = Database.Open(paths.DbPath(), NullLogger.Instance);
        change(new AdStore(connection, clock), connection);
    }

    private void StartRun() {
        using SqliteConnection connection = Database.Open(paths.DbPath(), NullLogger.Instance);
        new RunStore(connection).Start(AdFixtures.Now);
    }

    private Task<int> RunAsync(IAnsiConsole? output = null) {
        CliServices services = CliServices.Create(clock, output ?? console.Console, console.ErrorConsole, environment);
        System.CommandLine.RootCommand root = [new ReportCommand(services, environment, clock)];
        InvocationConfiguration configuration = new() { Error = console.ErrorConsole.Profile.Out.Writer };
        return root.Parse([ReportCommand.CommandName]).InvokeAsync(configuration, TestContext.Current.CancellationToken);
    }

    private Task<int> RunCommandAsync(string[] args, CancellationToken cancellationToken) {
        CliServices services = CliServices.Create(clock, console.Console, console.ErrorConsole, environment);
        System.CommandLine.RootCommand root = [
            new ReportCommand(services, environment, clock),
            new DevicesCommand(services, environment, clock, LinkEntry.OpenAsync),
            new PairCommand(services, environment, clock, LinkEntry.OpenAsync),
        ];
        return root.Parse(args).InvokeAsync(null, cancellationToken);
    }
}
