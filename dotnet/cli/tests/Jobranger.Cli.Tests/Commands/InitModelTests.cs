using System.Globalization;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Config;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class InitModelTests : IDisposable {
    private const string anthropicSecret = "anthropic_api_key";
    private const string routerSecret = "openrouter_api_key";
    private const string listedScenario = "listed";
    private const string outOfRangeScenario = "out-of-range";
    private const string unpricedScenario = "unpriced";
    private const string pickedScenario = "picked";

    private static readonly EnglishMessages english = new();

    private readonly InitHarness init = new();

    private object[] RouterFlow =>
        [InitFixtures.OpenRouter, InitFixtures.ApiKey, InitFixtures.RouterModel, string.Empty, .. init.AfterModel];

    public void Dispose() => init.Dispose();

    [Theory]
    [InlineData(Locales.English, 401, "✕ Anthropic rejected the key.")]
    [InlineData(Locales.Norwegian, 401, "✕ Anthropic avviste nøkkelen.")]
    [InlineData(Locales.English, 400, "✕ Anthropic rejected the key.")]
    [InlineData(Locales.English, 404, "✕ Anthropic rejected the key.")]
    public async Task ShouldAskAgain_WhenProviderRejectsKey(string language, int status, string line) {
        init.SetLanguage(language);
        IMessages messages = Messages.For(null, init.Environment);
        object[] answers = [InitFixtures.Anthropic, InitFixtures.ApiKey, InitFixtures.OtherKey, .. init.WebsiteFlow[2..]];
        ScriptedPrompter prompter = init.Prompter(answers);

        int exit = await init.InvokeAsync(
            init.Seams(prompter, FakeApiHandler.Json(status, InitFixtures.AuthRefused), InitHarness.Listing()));

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(line, init.Output, StringComparison.Ordinal);
        Assert.Equal(2, prompter.Asked.Count(message => message == messages.InitApiKey));
        Assert.Equal(InitFixtures.OtherKey, init.Store.Values[anthropicSecret]);
    }

    [Fact]
    public async Task ShouldAskAgain_WhenOpenRouterRejectsKey() {
        ScriptedPrompter prompter = init.Prompter([InitFixtures.OpenRouter, InitFixtures.ApiKey, .. RouterFlow[1..]]);

        int exit = await init.InvokeAsync(init.Seams(
            prompter,
            InitHarness.RouterListing(),
            FakeApiHandler.Json(401, InitFixtures.AuthRefused),
            InitHarness.RouterListing(),
            InitHarness.RouterKeyWorks()));

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(english.InitKeyRejected("OpenRouter"), init.Output, StringComparison.Ordinal);
        Assert.Equal(2, prompter.Asked.Count(message => message == english.InitApiKey));
    }

    [Theory]
    [InlineData(Locales.English, "✕ Enter the API key.")]
    [InlineData(Locales.Norwegian, "✕ Skriv inn API-nøkkelen.")]
    public async Task ShouldAskAgain_WhenOpenRouterKeyIsEmpty(string language, string line) {
        init.SetLanguage(language);
        IMessages messages = Messages.For(null, init.Environment);
        ScriptedPrompter prompter = init.Prompter([InitFixtures.OpenRouter, string.Empty, .. RouterFlow[1..]]);

        int exit = await init.InvokeAsync(init.Seams(prompter, InitHarness.RouterListing(), InitHarness.RouterKeyWorks()));

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(InitHarness.Lines(line), init.Output, StringComparison.Ordinal);
        Assert.Equal(2, prompter.Asked.Count(message => message == messages.InitApiKey));
        Assert.Equal(InitFixtures.ApiKey, init.Store.Values[routerSecret]);
    }

    [Theory]
    [InlineData(Locales.English, "http://user:Secret42@ollama.example.test", "✕ http://ollama.example.test did not answer as Ollama.", true)]
    [InlineData(Locales.English, "localhost:11434", "✕ localhost:11434 is not an http:// or https:// address.", false)]
    [InlineData(Locales.Norwegian, "localhost:11434", "✕ localhost:11434 er ikke en http://- eller https://-adresse.", false)]
    [InlineData(Locales.English, "ftp://user:Secret42@ollama.example.test", "✕ ftp://ollama.example.test is not an http:// or https:// address.", false)]
    [InlineData(Locales.English, "user_name:Secret42@box:11434", "✕ box:11434 is not an http:// or https:// address.", false)]
    [InlineData(Locales.English, "http://user:Secret42@ss@ollama.example.test:11434", "✕ Write @ in a password as %40.", false)]
    [InlineData(Locales.Norwegian, "http://user:Secret42@ss@ollama.example.test:11434", "✕ Skriv @ i et passord som %40.", false)]
    public async Task ShouldHidePassword_WhenOllamaRefusesUrlWithPassword(
        string language, string url, string line, bool refused) {
        init.SetLanguage(language);
        IMessages messages = Messages.For(null, init.Environment);
        ScriptedPrompter prompter = init.Prompter([InitFixtures.Ollama, url, .. init.OllamaFlow[1..]]);
        InitSeams seams = refused
            ? init.Seams(prompter, FakeApiHandler.Json(401, InitFixtures.EmptyOllamaList), InitHarness.OllamaListing())
            : init.Seams(prompter, InitHarness.OllamaListing());

        int exit = await init.InvokeAsync(seams);

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Contains(InitHarness.Lines(line), init.Output, StringComparison.Ordinal);
        Assert.DoesNotContain("Secret42", init.Output, StringComparison.Ordinal);
        if (!refused) {
            Assert.Equal(2, prompter.Asked.Count(message => message == messages.InitOllamaUrl));
            Assert.DoesNotContain(messages.InitTryAgain, prompter.Asked);
        }
    }



    [Theory]
    [InlineData("ANTHROPIC_API_KEY", InitFixtures.Smtp, "API key")]
    [InlineData("SMTP_PASSWORD", InitFixtures.Smtp, "SMTP password (Gmail: app password)")]
    [InlineData("RESEND_API_KEY", InitFixtures.Resend, "Resend API key")]
    public async Task ShouldSayVariableWins_WhenKeyVariableIsSet(string variable, string via, string prompt) {
        init.Environment[variable] = "value";
        await using FakeSmtpServer server = InitHarness.AcceptingServer();
        object[] answers = via == InitFixtures.Smtp ? init.SmtpFlow(server) : init.ResendFlow();

        int exit = await init.InvokeAsync(init.Seams(init.Prompter(answers), InitHarness.Listing()));

        int line = init.Output.IndexOf(english.InitEnvVarWins(variable), StringComparison.Ordinal);
        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.InRange(line, 0, init.Output.IndexOf($"? {prompt}", StringComparison.Ordinal));
    }

    [Theory]
    [InlineData(listedScenario, "")]
    [InlineData(outOfRangeScenario, "7e22")]
    [InlineData(outOfRangeScenario, "2")]
    [InlineData(unpricedScenario, "")]
    [InlineData(pickedScenario, "")]
    public async Task ShouldSaveListedPrice_WhenTableHasNoPrice(string scenario, string perToken) {
        object[] answers = scenario switch {
            listedScenario => RouterFlow,
            outOfRangeScenario =>
                [InitFixtures.OpenRouter, InitFixtures.ApiKey, InitFixtures.RouterModel, "1", "3", string.Empty, .. init.AfterModel],
            unpricedScenario =>
                [InitFixtures.Anthropic, InitFixtures.ApiKey, InitFixtures.UnpricedModel, "1,50", "3", string.Empty, .. init.AfterModel],
            _ => [InitFixtures.Ollama, "http://ollama.example.test:11434", .. init.OllamaFlow[2..]],
        };
        string list = InitFixtures.RouterList
            .Replace("0.00001", perToken, StringComparison.Ordinal)
            .Replace("0.00002", perToken, StringComparison.Ordinal);
        FakeApiHandler[] handlers = scenario switch {
            listedScenario => [InitHarness.RouterListing(), InitHarness.RouterKeyWorks()],
            outOfRangeScenario => [FakeApiHandler.Json(200, list), InitHarness.RouterKeyWorks()],
            unpricedScenario => [InitHarness.UnpricedListing()],
            _ => [InitHarness.OllamaListing()],
        };
        ScriptedPrompter prompter = init.Prompter(answers);

        int exit = await init.InvokeAsync(init.Seams(prompter, handlers));

        ModelConfig saved = init.Saved.Model;
        Assert.Equal(CliExitCodes.Ok, exit);
        switch (scenario) {
            case listedScenario:
                Assert.Equal(new PriceOverride(10m, 20m), saved.Price);
                Assert.DoesNotContain(english.InitPriceInput, prompter.Asked);
                break;
            case outOfRangeScenario:
                Assert.Equal(new PriceOverride(1m, 3m), saved.Price);
                Assert.Equal("Model One   no price", prompter.Choices[1][0].Label);
                break;
            case unpricedScenario:
                Assert.Equal(new PriceOverride(1.50m, 3m), saved.Price);
                break;
            default:
                Assert.Equal(
                    (ProviderName.Ollama, InitFixtures.OllamaModel, "http://ollama.example.test:11434"),
                    (saved.Provider, saved.Model, saved.OllamaUrl));
                break;
        }
    }


    [Theory]
    [InlineData(true)]
    [InlineData(false)]
    public async Task ShouldWarn_WhenUnpricedModelHasLimit(bool unpriced) {
        object[] answers = unpriced
            ? UnpricedFlow("5")
            : [InitFixtures.Anthropic, InitFixtures.ApiKey, InitFixtures.TableModel, "5", .. init.AfterModel];
        FakeApiHandler listing = unpriced ? InitHarness.UnpricedListing() : InitHarness.Listing();

        int exit = await init.InvokeAsync(init.Seams(init.Prompter(answers), listing));

        Assert.Equal(CliExitCodes.Ok, exit);
        Assert.Equal(unpriced, init.Output.Contains(english.UnpricedLimitWarning, StringComparison.Ordinal));
        if (!unpriced) {
            Assert.Equal(5m, init.Saved.Model.MonthlyLimitUsd);
        }
    }



    [Fact]
    public async Task ShouldDropControlCharacters_WhenModelNameHasThem() {
        const string spoofedList = """{"models":[{"name":"llama3:latest\u001b]0;spoof\u0007\u001b[2J"}]}""";
        ScriptedPrompter prompter = init.Prompter(InitFixtures.Ollama, string.Empty, ScriptedPrompter.Cancel);

        await init.InvokeAsync(init.Seams(prompter, FakeApiHandler.Json(200, spoofedList)));

        string label = Assert.Single(prompter.Choices[^1]).Label;
        Assert.DoesNotContain(label, char.IsControl);
        Assert.StartsWith("llama3:latest]0;spoof[2J", label, StringComparison.Ordinal);
    }

    private object[] UnpricedFlow(string limit) =>
        [InitFixtures.Anthropic, InitFixtures.ApiKey, InitFixtures.UnpricedModel, string.Empty, limit, .. init.AfterModel];
}
