using System.Buffers.Text;
using System.Collections;
using System.Runtime.Versioning;
using System.Security.Cryptography;
using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Messaging.Proofs;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Logging.Testing;
using Microsoft.Extensions.Time.Testing;
using NSec.Cryptography;
using LinkEntry = Jobranger.Cli.Features.Link.Link;

namespace Jobranger.Cli.Tests.Features.Link;

[UnsupportedOSPlatform("windows")]
public sealed class LinkTests : IDisposable {
    private const string secretName = "link-keys";
    private const string metadataName = "link.json";
    private const string lockName = "link.json.lock";
    private const string unpairHint = "run `jobranger unpair` to make new ones";
    private const string pythonFixtures = "TestData/Link";
    private const int concurrentLoads = 8;
    private const UnixFileMode readOnlyDir = UnixFileMode.UserRead | UnixFileMode.UserExecute;

    private static readonly string vectorKey = Base64Url.EncodeToString(SHA256.HashData("jobranger vector cli ed25519"u8));
    private static readonly string vectorPair = Pair(vectorKey, vectorKey);
    private static readonly TimeSpan shortWait = TimeSpan.FromMilliseconds(200);

    private readonly TempDir temp = new();
    private readonly TestDatabase db = new();
    private readonly FakeRelay relay = new(TimeProvider.System);
    private readonly HttpClient http;
    private readonly LinkParts parts;
    private readonly FileSecretStore file;

    public LinkTests() {
        file = new FileSecretStore(temp.File(SecretFixtures.FileName), NullLogger.Instance);
        http = relay.Client();
        parts = new LinkParts(new DeviceStore(db.Connection), new RelayApiClient(http, FakeRelay.Address, new FakeTimeProvider()), relay);
    }

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    public void Dispose() {
        http.Dispose();
        relay.Dispose();
        db.Dispose();
        File.SetUnixFileMode(temp.Path, FileModes.OwnerOnlyDir);
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldDeriveSameChannelId_WhenKeysCameFromPythonCli() {
        foreach (string name in new[] { SecretFixtures.FileName, metadataName }) {
            File.Copy(Path.Combine(AppContext.BaseDirectory, pythonFixtures, name), temp.File(name));
        }
        string pythonChannel = ReadMetadata(Path.Combine(AppContext.BaseDirectory, pythonFixtures))["channel"]!.GetValue<string>();

        using LinkKeyPair loaded = await Build(null).LoadOrCreateKeysAsync(Token);

        Assert.Equal(pythonChannel, loaded.Channel.Value);
    }

    [Theory]
    [InlineData("store")]
    [InlineData("metadata")]
    public async Task ShouldLoadStoredPair_WhenRotateDiedAfterStoringIt(string failure) {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        store.AfterWrite = failure == "store"
            ? () => throw new SecretStoreUnavailableException(secretName, FakeSecretStore.FailureReason)
            : () => File.SetUnixFileMode(temp.Path, readOnlyDir);
        await Assert.ThrowsAnyAsync<Exception>(() => Build(store).RotateKeysAsync(Token));
        store.AfterWrite = null;
        File.SetUnixFileMode(temp.Path, FileModes.OwnerOnlyDir);
        using LinkKeyPair stored = LinkKeys.Parse(store.Values[secretName]);

        using LinkKeyPair loaded = await Build(store).LoadOrCreateKeysAsync(Token);

        Assert.Equal(PublicKeys(stored), PublicKeys(loaded));
    }

    [Fact]
    public async Task ShouldKeepMetadata_WhenRotateCannotRemoveIt() {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        string recorded = File.ReadAllText(temp.File(metadataName));
        File.SetUnixFileMode(temp.Path, readOnlyDir);

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(() => Build(store).RotateKeysAsync(Token));

        Assert.Contains(metadataName, refused.Message, StringComparison.Ordinal);
        Assert.Equal(recorded, File.ReadAllText(temp.File(metadataName)));
    }

    [Theory]
    [InlineData("{}", UnixFileMode.None)]
    [InlineData("not json", PrivateFile.OwnerOnlyFileMode)]
    public async Task ShouldKeepMetadata_WhenSecretsFileCannotBeRead(string content, UnixFileMode mode) {
        using (await Build(null).LoadOrCreateKeysAsync(Token)) {
        }
        string recorded = File.ReadAllText(temp.File(metadataName));
        File.WriteAllText(file.Path, content);
        File.SetUnixFileMode(file.Path, mode);

        await Assert.ThrowsAsync<LinkKeyException>(() => Build(null).RotateKeysAsync(Token));

        Assert.Equal(recorded, File.ReadAllText(temp.File(metadataName)));
    }

    [Fact]
    public async Task ShouldRefuseNewKeys_WhenRecordedFileLostThePair() {
        using (await Build(null).LoadOrCreateKeysAsync(Token)) {
        }
        File.Delete(file.Path);

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(() => Build(null).LoadOrCreateKeysAsync(Token));

        Assert.StartsWith("link keys missing from recorded store store=file", refused.Message, StringComparison.Ordinal);
        Assert.False(File.Exists(file.Path));
    }

    [Fact]
    public async Task ShouldRefuseFileCopy_WhenRecordedSecretStoreIsGone() {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        await Credentials(null).SetSecretAsync(secretName, store.Values[secretName], Token);

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(() => Build(null).LoadOrCreateKeysAsync(Token));

        Assert.Contains("store=keyring", refused.Message, StringComparison.Ordinal);
    }

    [Theory]
    [InlineData(false, "recorded channel")]
    [InlineData(true, "agreement key")]
    public async Task ShouldThrow_WhenPairDiffersFromRecordedChannel(bool onlyAgreementDiffers, string expected) {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        store.Values[secretName] = onlyAgreementDiffers ? Pair(StoredField(store, "signing"), vectorKey) : vectorPair;

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(() => Build(store).LoadOrCreateKeysAsync(Token));

        Assert.Contains(expected + ", " + unpairHint, refused.Message, StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldKeepStoredPair_WhenRotateIsCanceledWaitingForLock() {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        string recorded = store.Values[secretName];
        using FileLock held = FileLock.Acquire(temp.File(lockName), TestWaits.Step, NullLogger.Instance, Token);
        using CancellationTokenSource deadline = CancellationTokenSource.CreateLinkedTokenSource(Token);
        deadline.CancelAfter(shortWait);

        await Assert.ThrowsAsync<OperationCanceledException>(() => Build(store).RotateKeysAsync(deadline.Token));

        Assert.Equal(recorded, store.Values[secretName]);
    }

    [Fact]
    public void ShouldReleaseBothKeys_WhenPairIsDisposed() {
        LinkKeyPair pair = LinkKeys.Parse(vectorPair);
        using Key other = Key.Create(KeyAgreementAlgorithm.X25519);

        pair.Dispose();

        Assert.Throws<ObjectDisposedException>(() => OwnershipProof.Sign(pair.Signing, OwnershipProof.PairStartPurpose, "nonce"));
        Assert.Throws<ObjectDisposedException>(() => KeyAgreementAlgorithm.X25519.Agree(pair.Agreement, other.PublicKey));
    }

    [Theory]
    [MemberData(nameof(InvalidPairs))]
    public async Task ShouldThrowWithoutKeyMaterial_WhenStoredPairIsInvalid(string stored) {
        FakeSecretStore store = new();
        store.Values[secretName] = stored;

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(() => Build(store).LoadOrCreateKeysAsync(Token));

        Assert.Contains("name=" + secretName, refused.Message, StringComparison.Ordinal);
        Assert.DoesNotContain(vectorKey, refused.ToString(), StringComparison.Ordinal);
    }

    [Theory]
    [InlineData(false, "cannot be checked store=keyring")]
    [InlineData(true, "differ between secret store and file, " + unpairHint)]
    public async Task ShouldRefuseAdoption_WhenNoSecretStoreCanBeChecked(bool storeHoldsOtherPair, string expected) {
        FakeSecretStore store = new();
        if (storeHoldsOtherPair) {
            store.Values[secretName] = vectorPair;
        }
        await Credentials(null).SetSecretAsync(
            secretName, storeHoldsOtherPair ? Pair(vectorKey, Base64Url.EncodeToString(new byte[32])) : vectorPair, Token);

        LinkKeyException refused = await Assert.ThrowsAsync<LinkKeyException>(
            () => Build(storeHoldsOtherPair ? store : null).LoadOrCreateKeysAsync(Token));

        Assert.Contains(expected, refused.Message, StringComparison.Ordinal);
        Assert.False(File.Exists(temp.File(metadataName)));
    }

    [Fact]
    public async Task ShouldRemoveStaleTemps_WhenTakingLock() {
        FakeSecretStore store = new();
        using (await Build(store).LoadOrCreateKeysAsync(Token)) {
        }
        File.Delete(temp.File(metadataName));
        string[] stale = [temp.File(".secrets.json.crashed.tmp"), temp.File(".link.json.crashed.tmp")];
        foreach (string path in stale) {
            File.WriteAllText(path, vectorPair);
        }

        using LinkKeyPair loaded = await Build(store).LoadOrCreateKeysAsync(Token);

        Assert.DoesNotContain(stale, File.Exists);
    }

    [Theory]
    [InlineData("load", "link.keys.created")]
    [InlineData("rotate", "link.keys.rotated")]
    public async Task ShouldLogEventWithoutKeyMaterial_WhenKeysAreWritten(string operation, string eventName) {
        FakeSecretStore store = new();
        FakeLogger logger = new();
        LinkEntry link = Build(store, logger);

        using LinkKeyPair written = operation == "load"
            ? await link.LoadOrCreateKeysAsync(Token)
            : await link.RotateKeysAsync(Token);

        IReadOnlyList<FakeLogRecord> records = logger.Collector.GetSnapshot();
        Assert.Equal([eventName], records.Select(record => record.Id.Name));
        Assert.DoesNotContain(records, record => KeyFields(store).Any(key => record.Message.Contains(key, StringComparison.Ordinal)));
    }

    [Fact]
    public async Task ShouldAgreeOnOneKeyPair_WhenLoadsRunTogether() {
        Task<LinkKeyPair>[] loads = [
            .. Enumerable.Range(0, concurrentLoads).Select(_ => Task.Run(() => Build(null).LoadOrCreateKeysAsync(Token), Token)),
        ];

        LinkKeyPair[] loaded = await Task.WhenAll(loads);

        Assert.Single(loaded.Select(pair => pair.Channel.Value).Distinct());
        foreach (LinkKeyPair pair in loaded) {
            pair.Dispose();
        }
    }

    public static TheoryData<string> InvalidPairs() => [
        JsonValue.Create(vectorKey).ToJsonString(),
        "{" + vectorKey,
        new JsonObject { ["agreement"] = vectorKey }.ToJsonString(),
        new JsonObject { ["signing"] = vectorKey }.ToJsonString(),
        Pair(vectorKey, Base64Url.EncodeToString(new byte[31])),
        "{\"signing\": \"" + vectorKey + "\", \"agreement\": 1234}",
    ];

    private static string Pair(string signing, string agreement) =>
        new JsonObject { ["signing"] = signing, ["agreement"] = agreement }.ToJsonString();

    private static JsonObject ReadMetadata(string dir) => JsonNode.Parse(File.ReadAllText(Path.Combine(dir, metadataName)))!.AsObject();

    private static string StoredField(FakeSecretStore store, string field) =>
        JsonNode.Parse(store.Values[secretName])![field]!.GetValue<string>();

    private static string[] KeyFields(FakeSecretStore store) => [StoredField(store, "signing"), StoredField(store, "agreement")];

    private static (string, string) PublicKeys(LinkKeyPair pair) => (pair.Channel.Value, pair.AgreementPublicKey);

    private Credentials Credentials(ISecretStore? store) => new(new Hashtable(), store, file);

    private LinkEntry Build(ISecretStore? store, ILogger? logger = null) =>
        new(Credentials(store), temp.Path, logger ?? NullLogger.Instance, parts);
}
