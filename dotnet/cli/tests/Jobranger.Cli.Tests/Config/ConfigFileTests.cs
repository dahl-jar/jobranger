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
    private static readonly string sample = TestData("config.yaml");

    private readonly TempDir temp = new();
    private readonly string path;

    public ConfigFileTests() {
        path = temp.File("config.yaml");
    }

    public void Dispose() => temp.Dispose();

    public static TheoryData<string, string, bool> SavedTexts() => new() {
        { sample, sample, true },
        { sample.ReplaceLineEndings("\r\n"), sample, true },
        { "\n" + sample, sample, true },
        { "\uFEFF" + sample, sample, true },
        { Reordered(), Reordered(), true },
        { WithoutFinalNewline(), WithoutFinalNewline() + "\n", true },
        {
            sample.Replace("# what to look for", "\n#what to look for", StringComparison.Ordinal),
            sample.Replace("relocate: true", "relocate: false", StringComparison.Ordinal),
            false
        },
    };

    [Theory]
    [MemberData(nameof(SavedTexts))]
    public void ShouldWriteSameText_WhenSavingUnchangedConfig(string text, string expected, bool relocate) {
        File.WriteAllText(path, text);
        AppConfig config = ConfigFile.Load(path, Home);

        ConfigFile.Save(path, config with { Targets = config.Targets with { Relocate = relocate } }, Home, NullLogger.Instance);

        Assert.Equal(expected, File.ReadAllText(path));
    }

    [Fact]
    public void ShouldReadEveryField_WhenConfigIsSaved() {
        AppConfig config = Full();

        ConfigFile.Save(path, config, Home, NullLogger.Instance);
        AppConfig loaded = ConfigFile.Load(path, Home);

        Assert.Equal(Describe(config), Describe(loaded));
    }

    [Fact]
    public void ShouldWriteFileWithMode0600_WhenSavingConfig() {
        ConfigFile.Save(path, Full(), Home, NullLogger.Instance);

        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }

    public static TheoryData<string, bool> UnsavableFiles() => new() {
        { "targets: [unclosed\n", false },
        { "version: 1\n...\n---\n[unclosed\n", false },
        { sample, true },
    };

    [Theory]
    [MemberData(nameof(UnsavableFiles))]
    public void ShouldKeepBrokenFile_WhenSavingOverInvalidYaml(string broken, bool invalidConfig) {
        File.WriteAllText(path, broken);
        AppConfig config = invalidConfig ? Full() with { Schedule = new ScheduleConfig { Times = ["25:00"] } } : Full();

        Assert.Throws<ConfigInvalidException>(() => ConfigFile.Save(path, config, Home, NullLogger.Instance));

        Assert.Equal(broken, File.ReadAllText(path));
    }

    private static string Reordered() {
        string notify = sample[sample.IndexOf("notify:\n", StringComparison.Ordinal)..sample.IndexOf(
            "language: nb\n", StringComparison.Ordinal)];
        return sample.Replace(notify, string.Empty, StringComparison.Ordinal)
            .Replace("version: 1\n", string.Empty, StringComparison.Ordinal)
            .Replace("# what to look for\n", notify + "version: 1\n# what to look for\n", StringComparison.Ordinal);
    }

    private static string WithoutFinalNewline() =>
        sample.Replace("language: nb\n# end of settings\n", "language: nb # last", StringComparison.Ordinal);

    private static string TestData(string name) =>
        File.ReadAllText(ConfigTestData(name));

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
