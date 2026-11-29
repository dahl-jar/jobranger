using System.Collections;
using System.CommandLine;
using System.Runtime.Versioning;
using System.Text;
using System.Text.Json.Nodes;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Time.Testing;
using RootCommand = Jobranger.Cli.Commands.RootCommand;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class DevicesCommandTests : IDisposable {
    private const string otherName = "Chrome on Linux";
    private const string keysFileFailed =
        "New link keys could not be made because jobranger cannot use {0} ({1}). "
        + "Fix or remove that file, then run jobranger unpair again.";
    private const string keysFileFailedNorwegian =
        "Nye koblingsnøkler kunne ikke lages fordi jobranger ikke kan bruke {0} ({1}). "
        + "Rett eller fjern filen, og kjør jobranger unpair på nytt.";
    private const string keysWriteOpening =
        "New link keys could not be made because jobranger cannot change {0} (";
    private const string keysWriteOpeningNorwegian =
        "Nye koblingsnøkler kunne ikke lages fordi jobranger ikke kan endre {0} (";
    private const string keysWriteAdvice =
        "). Make that file and its folder readable and writable, then run jobranger unpair again.";
    private const string keysWriteAdviceNorwegian =
        "). Gjør filen og mappen lesbare og skrivbare, og kjør jobranger unpair på nytt.";
    private const string notJsonReason = "not UTF-8 JSON";
    private const string notStringsReason = "not a JSON object of strings";
    private const string savedSecrets = "{\"smtp_password\": \"fake-password\"}";
    private const string logFile = "2026-10-25.jsonl";
    private const string metadataCause = "metadata";
    private const string lockHeldCause = "lock-held";
    private const string lockLinkCause = "lock-link";
    private const string stateDirCause = "state-dir";
    private const string secretsModeCause = "secrets-mode";
    private const string configReadOnlyCause = "config-read-only";
    private const string secretsInvalidCause = "secrets-invalid";
    private const string noReadCause = "no-read";
    private const string symlinkCause = "symlink";
    private const string readOnlyDirCause = "read-only-dir";
    private const UnixFileMode readOnlyDir = UnixFileMode.UserRead | UnixFileMode.UserExecute;

    private static readonly DateTimeOffset nextDay = DeviceFixtures.PairedAt.AddDays(1);

    private readonly TempDir temp = new();
    private readonly RecordingConsole console = new();
    private readonly Hashtable environment;
    private readonly FakeTimeProvider time = new(DeviceFixtures.PairedAt);
    private LinkCommandRun.LinkOpener openLink = Link.OpenAsync;

    public DevicesCommandTests() {
        time.SetLocalTimeZone(TimeZoneInfo.Utc);
        environment = CommandFixtures.Environment(temp, Locales.English);
    }

    public void Dispose() {
        console.Dispose();
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldPrintOneLineEach_WhenTwoBrowsersArePaired() {
        Seed(DeviceFixtures.OtherKey, otherName, nextDay);
        SeedBrowser();

        await RunAsync("devices", "list");

        Assert.Equal(
            [
                "AQEBAQEB  Firefox on macOS  paired 2026-10-25  last seen never",
                "AgICAgIC  Chrome on Linux  paired 2026-10-26  last seen never",
            ],
            console.Output.TrimEnd().Split(Environment.NewLine));
    }

    [Theory]
    [InlineData(Locales.English, "AQEB", false, CliExitCodes.Ok, "✓ Revoked Firefox on macOS.", 1)]
    [InlineData(Locales.Norwegian, "AQEB", false, CliExitCodes.Ok, "✓ Fjernet Firefox on macOS.", 1)]
    [InlineData(Locales.English, "zzzz", false, CliExitCodes.Failure, "No browser with id zzzz.", 2)]
    [InlineData(Locales.Norwegian, "zzzz", false, CliExitCodes.Failure, "Ingen nettleser med id zzzz.", 2)]
    [InlineData(Locales.English, "aqeb", false, CliExitCodes.Failure, "No browser with id aqeb.", 2)]
    [InlineData(Locales.English, "", false, CliExitCodes.Failure, "No browser with id .", 2)]
    [InlineData(
        Locales.English,
        "AQEB",
        true,
        CliExitCodes.Failure,
        "More than one browser has an id that starts with AQEB. Nothing was revoked. Use more of the id.",
        3)]
    [InlineData(
        Locales.Norwegian,
        "AQEB",
        true,
        CliExitCodes.Failure,
        "Flere nettlesere har en id som starter med AQEB. Ingenting ble fjernet. Bruk mer av id-en.",
        3)]
    public async Task ShouldRevokeOnlyThatBrowser_WhenPrefixIsUnique(
        string lang, string id, bool hasSibling, int expectedExit, string line, int remaining) {
        environment["LANG"] = lang;
        SeedBrowser();
        string other = Seed(DeviceFixtures.OtherKey, otherName, nextDay);
        if (hasSibling) {
            Seed(DeviceFixtures.SiblingKey, otherName, nextDay);
        }

        int exit = await RunAsync("devices", "revoke", id);

        Assert.Equal((expectedExit, line), (exit, console.Output.TrimEnd()));
        Assert.Equal(remaining, Remaining().Count);
        Assert.Contains(other, Remaining());
    }

    [Theory]
    [InlineData(Locales.English, 1, false, "✓ Unpaired 1 browser. The website can no longer reach this machine.")]
    [InlineData(Locales.English, 2, false, "✓ Unpaired 2 browsers. The website can no longer reach this machine.")]
    [InlineData(Locales.Norwegian, 1, false, "✓ Koblet fra 1 nettleser. Nettsiden kan ikke lenger nå denne maskinen.")]
    [InlineData(Locales.Norwegian, 2, false, "✓ Koblet fra 2 nettlesere. Nettsiden kan ikke lenger nå denne maskinen.")]
    [InlineData(Locales.English, 1, true, "✓ Unpaired 1 browser. The website can no longer reach this machine.")]
    public async Task ShouldMakeNewChannel_WhenUnpairing(string lang, int browsers, bool secretsRemoved, string line) {
        environment["LANG"] = lang;
        string before = await LoadChannelAsync();
        byte[][] keys = [DeviceFixtures.BrowserKey, DeviceFixtures.OtherKey];
        foreach (byte[] key in keys.Take(browsers)) {
            Seed(key, otherName, nextDay);
        }

        if (secretsRemoved) {
            File.Delete(SecretsPath());
        }

        int exit = await RunAsync("unpair");

        Assert.Equal((CliExitCodes.Ok, line), (exit, console.Output.TrimEnd()));
        Assert.NotEqual(before, RecordedChannel());
        Assert.Empty(Remaining());
    }

    [Fact]
    public async Task ShouldMakeNewKeys_WhenLinkMetadataIsBroken() {
        Directory.CreateDirectory(Path.GetDirectoryName(MetadataPath())!);
        File.WriteAllText(MetadataPath(), "{\"store\": \"keyring\"}");

        await RunAsync("unpair");

        Assert.Equal(RecordedChannel(), await LoadChannelAsync());
    }



    [Theory]
    [InlineData(Locales.English, metadataCause, keysWriteOpening, keysWriteAdvice)]
    [InlineData(Locales.Norwegian, metadataCause, keysWriteOpeningNorwegian, keysWriteAdviceNorwegian)]
    [InlineData(Locales.English, lockHeldCause, "Pairing is already running in another terminal.", "")]
    [InlineData(Locales.English, lockLinkCause, "Cannot read {0}.", "")]
    [InlineData(Locales.Norwegian, lockLinkCause, "Kan ikke lese {0}.", "")]
    [InlineData(Locales.English, stateDirCause, CommandFixtures.DirNotWritable, "")]
    [InlineData(Locales.English, secretsModeCause, "", "")]
    [InlineData(Locales.English, configReadOnlyCause, "", "")]
    [InlineData(Locales.English, secretsInvalidCause, "", "")]
    public async Task ShouldPrintKeysFailed_WhenRotationFails(string lang, string cause, string opening, string advice) {
        environment["LANG"] = lang;
        if (cause is secretsModeCause or secretsInvalidCause) {
            await LoadChannelAsync();
        }

        SeedBrowser();

        (int exit, string path) = await UnpairBrokenAsync(cause);

        Assert.Equal(CliExitCodes.Failure, exit);
        Assert.StartsWith(CommandFixtures.WithPath(opening, path), console.Output, StringComparison.Ordinal);
        Assert.EndsWith(advice, console.Output.TrimEnd(), StringComparison.Ordinal);
        Assert.Single(Remaining());
        if (cause == lockLinkCause) {
            Assert.Contains("lock_unreadable", LoggedFailures());
        }
    }

    [Theory]
    [InlineData(Locales.English, "not json", notJsonReason, keysFileFailed)]
    [InlineData(Locales.Norwegian, "not json", notJsonReason, keysFileFailedNorwegian)]
    [InlineData(Locales.English, "[]", notStringsReason, keysFileFailed)]
    [InlineData(Locales.English, "{\"smtp_password\": 1234}", notStringsReason, keysFileFailed)]
    [InlineData(Locales.English, "{\"smtp_password\": \"\\ud800\"}", notJsonReason, keysFileFailed)]
    public async Task ShouldAdviseRemoval_WhenSecretsContentIsInvalid(
        string lang, string content, string reason, string line) {
        environment["LANG"] = lang;
        string secrets = WriteSecrets(content);

        int exit = await RunAsync("unpair");

        Assert.Equal(
            (CliExitCodes.Failure, WithReason(line, secrets, reason)),
            (exit, console.Output.TrimEnd()));
    }

    [Theory]
    [InlineData(Locales.English, keysWriteOpening, keysWriteAdvice, "remove", noReadCause)]
    [InlineData(Locales.Norwegian, keysWriteOpeningNorwegian, keysWriteAdviceNorwegian, "fjern", noReadCause)]
    [InlineData(Locales.English, keysWriteOpening, keysWriteAdvice, "remove", symlinkCause)]
    [InlineData(Locales.English, keysWriteOpening, keysWriteAdvice, "remove", readOnlyDirCause)]
    [InlineData(Locales.Norwegian, keysWriteOpeningNorwegian, keysWriteAdviceNorwegian, "fjern", readOnlyDirCause)]
    public async Task ShouldNotAdviseRemoval_WhenSecretsFileHasNoReadPermission(
        string lang, string opening, string advice, string removal, string cause) {
        environment["LANG"] = lang;
        string secrets = SecretsPath();
        int exit;
        if (cause == readOnlyDirCause) {
            exit = await UnpairWithReadOnlyConfigAsync();
        } else if (cause == symlinkCause) {
            string target = temp.File("target.json");
            File.WriteAllText(target, savedSecrets);
            Directory.CreateDirectory(Path.GetDirectoryName(secrets)!);
            File.CreateSymbolicLink(secrets, target);
            exit = await RunAsync("unpair");
        } else {
            WriteSecrets(savedSecrets);
            File.SetUnixFileMode(secrets, UnixFileMode.None);
            exit = await RunAsync("unpair");
            File.SetUnixFileMode(secrets, PrivateFile.OwnerOnlyFileMode);
        }

        Assert.Equal(CliExitCodes.Failure, exit);
        Assert.StartsWith(CommandFixtures.WithPath(opening, secrets), console.Output, StringComparison.Ordinal);
        Assert.EndsWith(advice, console.Output.TrimEnd(), StringComparison.Ordinal);
        Assert.DoesNotContain(removal, console.Output, StringComparison.Ordinal);
        Assert.Equal(savedSecrets, File.ReadAllText(secrets));
        Assert.Equal(cause == symlinkCause, console.Output.Contains("symbolic link", StringComparison.Ordinal));
    }

    [Theory]
    [InlineData(typeof(IOException), "devices", "list")]
    [InlineData(typeof(UnauthorizedAccessException), "devices", "list")]
    [InlineData(typeof(IOException), "devices", "revoke", "unknown")]
    [InlineData(typeof(IOException), "unpair")]
    public async Task ShouldExitWithoutTrace_WhenOutputCannotBeWritten(Type failure, params string[] args) {
        int exit = await RunBrokenAsync(failure, args);

        Assert.Equal(
            (CliExitCodes.Failure, "", "devices.failed output_failed"),
            (exit, console.Errors, CommandFixtures.LoggedFailures(LogDir())));
    }

    [Fact]
    public async Task ShouldExitWithoutTrace_WhenFailureLineCannotBeWritten() {
        CommandFixtures.MarkSchemaTooNew(DatabasePath());

        int exit = await RunBrokenAsync(typeof(IOException), "devices", "list");

        Assert.Equal(
            (CliExitCodes.Failure, "", "devices.failed schema_too_new, devices.failed output_failed"),
            (exit, console.Errors, CommandFixtures.LoggedFailures(LogDir())));
    }


    [Fact]
    public async Task ShouldReturnUsageCode_WhenRevokeHasNoId() {
        RootCommand root = new(Services());

        int exit = await root.RunAsync(["devices", "revoke"], TestContext.Current.CancellationToken);

        Assert.Equal((CliExitCodes.Usage, ""), (exit, console.Output));
        Assert.Contains(new EnglishMessages().InvalidArguments, console.Errors, StringComparison.Ordinal);
    }





    [Fact]
    public async Task ShouldKeepNewKeys_WhenBrowserRemovalFails() {
        string before = await LoadChannelAsync();
        SeedBrowser();
        using (SqliteConnection database = OpenDatabase()) {
            SqlCommands.Execute(
                database, null, "CREATE TRIGGER keep_devices BEFORE DELETE ON devices BEGIN SELECT RAISE(ABORT, 'kept'); END");
        }

        int exit = await RunAsync("unpair");

        Assert.Equal(
            (CliExitCodes.Failure, CommandFixtures.WithPath(CommandFixtures.DatabaseUnreadable, DatabasePath())),
            (exit, console.Output));
        Assert.NotEqual(before, RecordedChannel());
        Assert.Single(Remaining());
    }

    private static string WithReason(string line, string path, string reason) => string.Format(line, path, reason);

    private CliServices Services() => CliServices.Create(time, console.Console, console.ErrorConsole, environment);

    private Task<int> RunAsync(params string[] args) {
        CliServices services = Services();
        System.CommandLine.RootCommand root = [
            new DevicesCommand(services, environment, time, openLink),
            new UnpairCommand(services, environment, openLink),
        ];
        return root.Parse(args).InvokeAsync(null, TestContext.Current.CancellationToken);
    }

    private Task<int> RunBrokenAsync(Type failure, params string[] args) {
        CliServices services = CliServices.Create(
            time, CommandFixtures.BrokenConsole(failure), console.ErrorConsole, environment);
        System.CommandLine.RootCommand root = [
            new DevicesCommand(services, environment, time, openLink),
            new UnpairCommand(services, environment, openLink),
        ];
        InvocationConfiguration configuration = new() { Error = console.ErrorConsole.Profile.Out.Writer };
        return root.Parse(args)
            .InvokeAsync(configuration, TestContext.Current.CancellationToken)
            .WaitAsync(TestWaits.Step, TestContext.Current.CancellationToken);
    }

    private string LogDir() => Path.Combine(temp.Path, "state", "logs");

    private async Task<(int Exit, string Path)> UnpairBrokenAsync(string cause) {
        Paths paths = new(environment);
        switch (cause) {
            case lockHeldCause: {
                    using FileLock held = FileLock.TryAcquire(paths.PairLockPath(), NullLogger.Instance)!;
                    return (await RunAsync("unpair"), string.Empty);
                }
            case lockLinkCause: {
                    string lockPath = paths.PairLockPath();
                    string target = temp.File("target.lock");
                    File.WriteAllBytes(target, []);
                    Directory.CreateDirectory(Path.GetDirectoryName(lockPath)!);
                    File.CreateSymbolicLink(lockPath, target);
                    return (await RunAsync("unpair"), lockPath);
                }
            case stateDirCause: {
                    string state = FolderUnderReadOnlyParent();
                    environment["JOBRANGER_STATE_DIR"] = state;
                    return (await RunAsync("unpair"), state);
                }
            case secretsModeCause:
                File.SetUnixFileMode(SecretsPath(), UnixFileMode.None);
                return (await RunAsync("unpair"), string.Empty);
            case configReadOnlyCause:
                return (await UnpairWithReadOnlyConfigAsync(), string.Empty);
            case secretsInvalidCause:
                WriteSecrets("not json");
                return (await RunAsync("unpair"), string.Empty);
            default:
                Directory.CreateDirectory(MetadataPath());
                return (await RunAsync("unpair"), MetadataPath());
        }
    }

    private async Task<int> UnpairWithReadOnlyConfigAsync() {
        string secrets = WriteSecrets(savedSecrets);
        string config = Path.GetDirectoryName(secrets)!;
        File.WriteAllBytes(secrets + ".lock", []);
        File.WriteAllBytes(MetadataPath() + ".lock", []);
        File.SetUnixFileMode(config, readOnlyDir);
        try {
            return await RunAsync("unpair");
        } finally {
            File.SetUnixFileMode(config, FileModes.OwnerOnlyDir);
        }
    }

    private string FolderUnderReadOnlyParent() {
        string parent = temp.File("read-only");
        Directory.CreateDirectory(parent);
        File.SetUnixFileMode(parent, readOnlyDir);
        return Path.Combine(parent, "folder");
    }

    private string WriteSecrets(string content) {
        string secrets = SecretsPath();
        Directory.CreateDirectory(Path.GetDirectoryName(secrets)!);
        File.WriteAllText(secrets, content);
        return secrets;
    }

    private string SecretsPath() => new Paths(environment).SecretsPath();

    private SqliteConnection OpenDatabase() => Database.Open(DatabasePath(), NullLogger.Instance);

    private void SeedBrowser() => Seed(DeviceFixtures.BrowserKey, DeviceFixtures.BrowserName, DeviceFixtures.PairedAt);

    private string Seed(byte[] key, string name, DateTimeOffset at) {
        using SqliteConnection database = OpenDatabase();
        return new DeviceStore(database).Add(key, name, at);
    }

    private IReadOnlyList<string> Remaining() {
        using SqliteConnection database = OpenDatabase();
        return [.. new DeviceStore(database).List().Select(device => device.Id)];
    }

    private async Task<string> LoadChannelAsync() {
        await using Link link = await Link.OpenAsync(
            environment,
            new Paths(environment),
            ServiceUrls.From(environment),
            NullLogger.Instance,
            TestContext.Current.CancellationToken);
        using LinkKeyPair keys = await link.LoadOrCreateKeysAsync(TestContext.Current.CancellationToken);
        return keys.Channel.Value;
    }

    private string RecordedChannel() {
        FileSecretStore store = new(MetadataPath(), NullLogger.Instance);
        LinkMetadata metadata = LinkMetadata.Read(store)!;
        return metadata.Channel;
    }

    private string MetadataPath() => Path.Combine(temp.Path, "config", LinkMetadata.FileName);

    private string?[] LoggedFailures() => [.. LogEntries().Select(line => (string?)line["failure"])];

    private IReadOnlyList<JsonObject> LogEntries() =>
        LogLines.Read(Path.Combine(LogDir(), logFile));

    private string DatabasePath() {
        string dataDir = Path.Combine(temp.Path, "data");
        Directory.CreateDirectory(dataDir);
        return Path.Combine(dataDir, "jobranger.db");
    }
}
