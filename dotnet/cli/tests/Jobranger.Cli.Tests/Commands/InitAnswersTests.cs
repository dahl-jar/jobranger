using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Config;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using CatalogueEntry = Jobranger.Cli.Catalogue.Catalogue;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class InitAnswersTests : IDisposable {
    private static readonly EnglishMessages english = new();

    private readonly InitHarness init = new();

    public void Dispose() => init.Dispose();

    [Theory]
    [InlineData("", false, null)]
    [InlineData("Bergen, ,Oslo", true, null)]
    [InlineData("Bergen, ,Oslo", false, null)]
    [InlineData("", false, ConfigKeys.Finn)]
    [InlineData("", false, ConfigKeys.LinkedIn)]
    public async Task ShouldSaveLimits_WhenAnswered(string places, bool relocate, string? picked) {
        bool hasPlaces = places.Length > 0;
        object[] answers = [
            .. InitHarness.ModelAnswers, .. init.YouAnswers, new[] { "senior" }, new[] { "6+" }, false, places,
            .. hasPlaces ? [relocate] : Array.Empty<object>(),
            .. picked is null ? [false] : new object[] { true, new[] { picked } },
            .. InitHarness.WebsiteAnswers,
        ];
        ScriptedPrompter prompter = init.Prompter(answers);

        int exit = await init.InvokeAsync(init.Seams(prompter, InitHarness.Listing()));

        Limits saved = init.Saved.Targets.Limits;
        SourcesConfig sources = init.Saved.Sources;
        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Equal(["senior"], saved.Levels);
        Assert.Equal(["6+"], saved.Years);
        Assert.False(saved.HideMasters);
        Assert.Equal(hasPlaces ? ["Bergen", "Oslo"] : [], init.Saved.Targets.Places);
        if (hasPlaces) {
            Assert.Equal(relocate, init.Saved.Targets.Relocate);
        }

        Assert.Equal(
            (picked == ConfigKeys.Finn, picked == ConfigKeys.LinkedIn),
            (sources.Finn, sources.LinkedIn));
        Assert.Equal(CatalogueEntry.Load().DefaultEmployerFeeds(), sources.EmployerFeeds);
        Assert.Equal((false, true), (init.Saved.Notify.Email.On, init.Saved.Notify.Website));
        Assert.DoesNotContain(english.InitAddress, prompter.Asked);
        if (hasPlaces) {
            Assert.Contains(
                InitHarness.Lines(relocate ? "  Bergen, Oslo, open to moving" : "  Bergen, Oslo"),
                init.Output,
                StringComparison.Ordinal);
        }
    }





    [Theory]
    [InlineData("A config already", false)]
    [InlineData("Try again", true)]
    [InlineData("Hide ads", true)]
    [InlineData("Open to moving", true)]
    [InlineData("Turn on FINN", false)]
    public async Task ShouldOfferDefault_WhenConfirmIsAsked(string prompt, bool expected) {
        init.WriteOldConfig(InitFixtures.OldConfig);
        ScriptedPrompter prompter = init.Prompter([
            true, InitFixtures.OpenRouter, InitFixtures.ApiKey, true, InitFixtures.ApiKey, InitFixtures.RouterModel, string.Empty,
            .. init.YouAnswers, InitFixtures.DefaultLevels, InitFixtures.DefaultYears, true, "Bergen", true, false,
            .. InitHarness.WebsiteAnswers,
        ]);

        int exit = await init.InvokeAfterRefusalAsync(prompter);

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Equal(
            expected, Assert.Single(prompter.ConfirmDefaults, asked => asked.Message.StartsWith(prompt, StringComparison.Ordinal)).Default);
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public async Task ShouldSendTestEmail_WhenTransportIsSmtp(bool resend) {
        await using FakeSmtpServer server = InitHarness.AcceptingServer();
        object[] flow = resend ? init.ResendFlow() : init.SmtpFlow(server);

        int exit = await init.InvokeAsync(init.Seams(init.Prompter(flow), InitHarness.Listing()));

        EmailConfig saved = init.Saved.Notify.Email;
        if (resend) {
            Assert.Equal(
                (CliExitCodes.Ok, $"Bearer {DeliveryFixtures.ResendKey}", MailAddresses.DefaultResendSender, EmailVia.Resend, true),
                (exit, Assert.Single(init.ResendHandler.Requests).Headers["Authorization"], saved.Sender, saved.Via, saved.On));
            Assert.Equal(DeliveryFixtures.ResendKey, init.Store.Values[Credentials.ResendKeyName]);
            return;
        }

        Assert.Equal(
            (CliExitCodes.Ok, server.Url(InitFixtures.Smtp), DeliveryFixtures.Address, true),
            (exit, saved.SmtpUrl, saved.SmtpUser, saved.On));
        Assert.Contains(ConfigFixtures.Secret, server.DecodedLogin(), StringComparison.Ordinal);
        Assert.Contains("jobranger test email", Encoding.Latin1.GetString(Assert.Single(server.Messages)), StringComparison.Ordinal);
        Assert.Contains(english.InitTestSent(DeliveryFixtures.Address), init.Output, StringComparison.Ordinal);
        Assert.Equal(ConfigFixtures.Secret, init.Store.Values[Credentials.SmtpPasswordName]);
    }
}
