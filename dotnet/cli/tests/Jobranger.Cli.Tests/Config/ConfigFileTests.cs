using System.Runtime.Versioning;
using Jobranger.Cli.Catalogue;
using Jobranger.Cli.Config;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Microsoft.Extensions.Logging.Abstractions;
using static Jobranger.Cli.Tests.Mocks.ConfigFixtures;

namespace Jobranger.Cli.Tests.Config;

[UnsupportedOSPlatform("windows")]
public sealed class ConfigFileTests : IDisposable {
    private readonly TempDir temp = new();
    private readonly string path;

    public ConfigFileTests() {
        path = temp.File("config.yaml");
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldReadEveryField_WhenConfigIsSaved() {
        AppConfig config = Full();

        ConfigFile.Save(path, config, Home, NullLogger.Instance);
        AppConfig loaded = ConfigFile.Load(path, Home);

        Assert.Equal(Describe(config), Describe(loaded));
        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }

    private static AppConfig Full() => new() {
        Profile = new ProfileRef("/home/user/.config/jobranger/profile.yaml", "cv.pdf", "2026-10-01T08:00:00+00:00"),
        Targets = new Targets {
            Subfields = ["backend", "ml_ai"],
            Limits = new Limits { Levels = ["junior", "senior"], Years = ["6+"], HideMasters = false },
            Places = ["Bergen", "Ålesund"],
            Relocate = false,
        },
        Sources = new SourcesConfig {
            Nav = false,
            Employers = false,
            Finn = true,
            LinkedIn = true,
            EmployerFeeds =
                [new EmployerFeed("ashby", "employer", "Employer: Oslo", "https://jobs.example.test/employer")],
        },
        Schedule = new ScheduleConfig { Times = ["06:30", "18:45"] },
        Model = new ModelConfig {
            Provider = ProviderName.OpenRouter,
            Model = "provider/model-1",
            OllamaUrl = "https://box:11434",
            MonthlyLimitUsd = 12.5m,
            Price = new PriceOverride(0.8m, 4m),
        },
        Notify = new NotifyConfig {
            Website = false,
            Email = new EmailConfig {
                On = true,
                Address = "user@bø.example",
                Via = EmailVia.Resend,
                SmtpUrl = "smtps://smtp.example.test",
                SmtpUser = "user",
                Sender = "jobranger <user@example.test>",
            },
        },
        Language = Language.Nb,
    };

    private static string Describe(AppConfig config) => string.Join(
        " | ",
        config with {
            Targets = null!,
            Sources = null!,
            Schedule = null!,
        },
        string.Join(",", config.Targets.Subfields),
        string.Join(",", config.Targets.Limits.Levels),
        string.Join(",", config.Targets.Limits.Years),
        config.Targets.Limits.HideMasters,
        string.Join(",", config.Targets.Places),
        config.Targets.Relocate,
        config.Sources with { EmployerFeeds = [] },
        string.Join(",", config.Sources.EmployerFeeds),
        string.Join(",", config.Schedule.Times));
}
