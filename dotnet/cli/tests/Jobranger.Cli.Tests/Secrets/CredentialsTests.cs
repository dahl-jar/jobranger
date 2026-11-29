using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Secrets;

[UnsupportedOSPlatform("windows")]
public sealed class CredentialsTests : IDisposable {
    private const string otherName = "openai_api_key";
    private const string storeKey = "sk-store-1234";
    private const string envKey = "sk-env-1234";
    private const string otherKey = "sk-other-1234";
    private const string configDirVariable = "JOBRANGER_CONFIG_DIR";

    private readonly TempDir temp = new();
    private readonly Hashtable environment = new();
    private readonly FileSecretStore file;

    public CredentialsTests() {
        Paths paths = new(new Hashtable { [configDirVariable] = temp.Path });
        file = new FileSecretStore(paths.SecretsPath(), NullLogger.Instance);
    }

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    public void Dispose() => temp.Dispose();

    [Fact]
    public async Task ShouldReturnEnvValue_WhenStoreAlsoHoldsSecret() {
        FakeSecretStore store = StoreHoldingKey();
        environment["ANTHROPIC_API_KEY"] = envKey;

        string? secret = await Build(store).GetSecretAsync(SecretFixtures.SecretName, Token);

        Assert.Equal(envKey, secret);
    }

    [Fact]
    public async Task ShouldThrowWithoutFileFallback_WhenStoreFails() {
        WriteFileKey();
        Credentials credentials = Build(new FakeSecretStore { IsBroken = true });

        await Assert.ThrowsAsync<SecretStoreUnavailableException>(
            () => credentials.SetSecretAsync(SecretFixtures.SecretName, storeKey, Token));
        Assert.Equal(new Dictionary<string, string> { [SecretFixtures.SecretName] = SecretFixtures.FileValue }, file.Load());
    }

    [Fact]
    public async Task ShouldStoreInStore_WhenStoreExists() {
        WriteFile($"{{\"{SecretFixtures.SecretName}\": \"{SecretFixtures.FileValue}\", \"{otherName}\": \"{otherKey}\"}}");
        FakeSecretStore store = new();

        SecretLocation location = await Build(store).SetSecretAsync(SecretFixtures.SecretName, storeKey, Token);

        Assert.Equal(SecretLocation.Store, location);
        Assert.Equal(storeKey, store.Values[SecretFixtures.SecretName]);
        Assert.Equal(new Dictionary<string, string> { [otherName] = otherKey }, file.Load());
    }

    [Fact]
    public async Task ShouldKeepOtherSecrets_WhenStoringInFile() {
        WriteFile(SecretFixtures.FileJson(otherName, otherKey));

        SecretLocation location = await Build(null).SetSecretAsync(SecretFixtures.SecretName, SecretFixtures.FileValue, Token);

        Assert.Equal(SecretLocation.File, location);
        Assert.Equal(
            new Dictionary<string, string> { [otherName] = otherKey, [SecretFixtures.SecretName] = SecretFixtures.FileValue },
            file.Load());
    }

    private Credentials Build(ISecretStore? store) => new(environment, store, file);

    private static FakeSecretStore StoreHoldingKey() {
        FakeSecretStore store = new();
        store.Values[SecretFixtures.SecretName] = storeKey;
        return store;
    }

    private void WriteFileKey() =>
        WriteFile(SecretFixtures.FileJson(SecretFixtures.SecretName, SecretFixtures.FileValue));

    private void WriteFile(string content) {
        File.WriteAllText(file.Path, content);
        File.SetUnixFileMode(file.Path, FileModes.OwnerReadWrite);
    }
}
