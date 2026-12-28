using Jobranger.Cli.Config;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Config;

public sealed class BrokenConfigTests {
    [Theory]
    [InlineData("01-unterminated-quote.yaml", "01-unterminated-quote.yaml", nameof(ConfigProblem.NotYaml))]
    [InlineData("04-duplicate.yaml", "model.model", nameof(ConfigProblem.DuplicateKey))]
    [InlineData("05-alias.yaml", "notify.email.smtp_user", nameof(ConfigProblem.AliasUsed))]
    [InlineData("07-latin1.yaml", "07-latin1.yaml", nameof(ConfigProblem.NotUtf8))]
    [InlineData("08-bool-wrong.yaml", "sources.nav", nameof(ConfigProblem.NotBoolean))]
    [InlineData("09-number-wrong.yaml", "model.monthly_limit_usd", nameof(ConfigProblem.NotNumber))]
    [InlineData("10-provider-choice.yaml", "model.provider", nameof(ConfigProblem.NotChoice))]
    [InlineData("11-role-choice.yaml", "targets.subfields.1", nameof(ConfigProblem.NotChoice))]
    [InlineData("13-smtp-userinfo.yaml", "notify.email.smtp_url", nameof(ConfigProblem.NotSmtpUrl))]
    [InlineData("14-address.yaml", "notify.email.address", nameof(ConfigProblem.NotAddress))]
    [InlineData("15-ollama.yaml", "model.ollama_url", nameof(ConfigProblem.NotOllamaUrl))]
    [InlineData("16-time.yaml", "schedule.times.0", nameof(ConfigProblem.RunTimeFormat))]
    [InlineData("17-text-is-list.yaml", "model.model", nameof(ConfigProblem.NotText))]
    [InlineData("18-section-is-text.yaml", "targets", nameof(ConfigProblem.NotSection))]
    [InlineData("19-root-scalar.yaml", "19-root-scalar.yaml", nameof(ConfigProblem.NotSection))]
    [InlineData("25-tab-indent.yaml", "25-tab-indent.yaml", nameof(ConfigProblem.NotYaml))]
    [InlineData("26-no-profile.yaml", "profile", nameof(ConfigProblem.Required))]
    [InlineData("28-price-missing.yaml", "model.price.output_per_mtok", nameof(ConfigProblem.Required))]
    [InlineData("30-amount-neg.yaml", "model.monthly_limit_usd", nameof(ConfigProblem.AmountOutOfRange))]
    [InlineData("31-complex-key.yaml", "31-complex-key.yaml", nameof(ConfigProblem.NotYaml))]
    [InlineData("32-feed-kind.yaml", "sources.employer_feeds.0.kind", nameof(ConfigProblem.NotChoice))]
    [InlineData("36-sender-two.yaml", "notify.email.sender", nameof(ConfigProblem.NotSender))]
    [InlineData("37-nul-byte.yaml", "37-nul-byte.yaml", nameof(ConfigProblem.NotYaml))]
    [InlineData("40-places-text.yaml", "targets.places", nameof(ConfigProblem.NotList))]
    [InlineData("42-profile-no-path.yaml", "profile.path", nameof(ConfigProblem.Required))]
    [InlineData("43-profile-path-empty.yaml", "profile.path", nameof(ConfigProblem.Required))]
    [InlineData("45-places-nested.yaml", "targets.places.0", nameof(ConfigProblem.NotText))]
    public void ShouldReportLocation_WhenConfigFileIsBroken(string file, string location, string problem) {
        string path = ConfigFixtures.ConfigTestData("Broken", file);

        ConfigInvalidException invalid = Assert.Throws<ConfigInvalidException>(
            () => ConfigFile.Load(path, ConfigFixtures.Home));

        ConfigError first = invalid.Errors[0];
        Assert.Equal((location, Enum.Parse<ConfigProblem>(problem)), (first.Location, first.Problem));
        Assert.DoesNotContain(ConfigFixtures.Secret, invalid.ToString(), StringComparison.Ordinal);
    }
}
