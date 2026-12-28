using System.Runtime.Versioning;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Setup;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using SetupEntry = Jobranger.Cli.Features.Setup.Setup;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class InitCommandTests : IDisposable {
    private const string corruptSecrets = "{not json";
    private const string validSecrets = "{}";

    private static readonly EnglishMessages english = new();

    private readonly InitHarness init = new();

    public void Dispose() => init.Dispose();

    [Fact]
    public async Task ShouldKeepConfig_WhenUserDeclinesStartOver() {
        byte[] old = init.WriteOldConfig(InitFixtures.OldConfig);
        ScriptedPrompter prompter = init.Prompter(false);

        int exit = await InvokeWithModeAsync(init.Paths.ConfigDir(), UnixFileMode.UserRead | UnixFileMode.UserExecute, prompter);

        Assert.Equal((CliExitCodes.Ok, 1), (exit, prompter.Asked.Count));
        Assert.Equal(old, File.ReadAllBytes(init.Paths.ConfigPath()));
    }

    [Fact]
    public async Task ShouldNotWriteConfig_WhenSecretWriteFails() {
        await using FakeSmtpServer server = InitHarness.AcceptingServer();
        int writes = 0;
        List<bool> configAtWrite = [];
        init.Store.AfterWrite = () => {
            configAtWrite.Add(File.Exists(init.Paths.ConfigPath()));
            if (++writes == 2) {
                throw new SecretStoreUnavailableException(Credentials.SmtpPasswordName, FakeSecretStore.FailureReason);
            }
        };

        int exit = await init.InvokeAsync(init.Seams(init.Prompter(init.SmtpFlow(server)), InitHarness.Listing()));

        Assert.All(configAtWrite, atWrite => Assert.False(atWrite));
        Assert.Equal(
            (CliExitCodes.Failure, false),
            (exit, File.Exists(init.Paths.ConfigPath())));
        Assert.EndsWith(
            InitHarness.Lines(english.InitSecretStoreFailed, english.InitSecretsKept), init.Output, StringComparison.Ordinal);
        Assert.Equal("init.failed secret_store_failed", CommandFixtures.LoggedFailure(init.Paths));
    }

    [Theory]
    [InlineData(Locales.English, true, false, "Cannot read {0}. Fix or remove the file, then run jobranger init again.")]
    [InlineData(Locales.English, false, true, "Cannot read {0}. Fix or remove the file, then run jobranger init again.")]
    public async Task ShouldStopBeforeSecretPrompt_WhenSecretsFileIsUnreadable(
        string language, bool hasStore, bool isLink, string line) {
        init.SetLanguage(language);
        Directory.CreateDirectory(init.Paths.ConfigDir());
        WriteUnreadableSecrets(isLink);
        ScriptedPrompter prompter = init.Prompter(InitFixtures.Anthropic);

        int exit = await init.InvokeAsync(InitFixtures.Seams(prompter, hasStore ? init.Store : null));

        Assert.Equal((CliExitCodes.Failure, Located(line, init.Paths.SecretsPath())), (exit, init.LastLine));
        Assert.Single(prompter.Asked);
    }

    [Theory]
    [InlineData(18, true)]
    [InlineData(0, false)]
    public async Task ShouldSaveNothing_WhenCancelled(int position, bool hasOldConfig) {
        byte[]? old = hasOldConfig ? init.WriteOldConfig(InitFixtures.OldConfig) : null;
        await using FakeSmtpServer server = InitHarness.AcceptingServer();
        object[] flow = init.SmtpFlow(server);
        object[] answers = hasOldConfig ? [true, .. flow] : flow;
        answers[position] = ScriptedPrompter.Cancel;
        ScriptedPrompter prompter = init.Prompter(answers);
        prompter.OnAsk = () => {
            Assert.Equal(old, File.Exists(init.Paths.ConfigPath()) ? File.ReadAllBytes(init.Paths.ConfigPath()) : null);
            Assert.False(File.Exists(init.Paths.SecretsPath()));
            Assert.Empty(init.Store.Values);
        };

        int exit = await init.InvokeAsync(init.Seams(prompter, InitHarness.Listing()));

        Assert.Equal((RunCommandFixtures.Interrupted, english.InitCancelled), (exit, init.LastLine));
        Assert.Equal(old, File.Exists(init.Paths.ConfigPath()) ? File.ReadAllBytes(init.Paths.ConfigPath()) : null);
        Assert.Empty(init.Store.Values);
        Assert.False(File.Exists(init.Paths.SecretsPath()));
        Assert.Equal(hasOldConfig, Directory.Exists(init.Paths.ConfigDir()));

        StubStep step = new(
            config => ValidConfig(config) with { Schedule = new ScheduleConfig { Times = ["25:00"] } }, ConfigFixtures.Secret);
        object[] startOver = hasOldConfig ? [true] : [];
        SetupContext context = init.Context(init.Prompter(startOver));
        SetupEntry setup = new(context, [step], new SetupSecrets(context));

        await Assert.ThrowsAsync<ConfigInvalidException>(() => setup.RunInitAsync(TestContext.Current.CancellationToken));

        Assert.Equal(old, File.Exists(init.Paths.ConfigPath()) ? File.ReadAllBytes(init.Paths.ConfigPath()) : null);
        Assert.Empty(init.Store.Values);
    }

    private static string Located(string line, string path) => line.Replace("{0}", path, StringComparison.Ordinal);

    private void WriteUnreadableSecrets(bool isLink) {
        if (!isLink) {
            File.WriteAllText(init.Paths.SecretsPath(), corruptSecrets);
            return;
        }
        string target = init.TempFile("target.json");
        File.WriteAllText(target, validSecrets);
        File.CreateSymbolicLink(init.Paths.SecretsPath(), target);
    }

    private async Task<int> InvokeWithModeAsync(string dir, UnixFileMode mode, ScriptedPrompter prompter) {
        File.SetUnixFileMode(dir, mode);
        try {
            return await init.InvokeAsync(init.Seams(prompter));
        } finally {
            File.SetUnixFileMode(dir, FileModes.OwnerOnlyDir);
        }
    }

    private AppConfig ValidConfig(AppConfig config) => config with { Profile = new ProfileRef(init.Profile) };

    private sealed class StubStep(Func<AppConfig, AppConfig> change, string? secret = null) : ISetupStep {
        public const string Name = "t";

        public string Title => Name;

        public Task<InitState> RunAsync(InitState state, CancellationToken cancellationToken) {
            InitState changed = state with { Config = change(state.Config) };
            return Task.FromResult(secret is null ? changed : changed.WithSecret(Credentials.SmtpPasswordName, secret));
        }
    }
}
