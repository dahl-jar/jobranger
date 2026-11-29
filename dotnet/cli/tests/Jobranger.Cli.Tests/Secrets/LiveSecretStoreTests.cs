using System.Collections;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Secrets;

[Collection(LiveSecretStores.Collection)]
public sealed class LiveSecretStoreTests : IAsyncDisposable {
    private readonly List<(string Service, string Name)> written = [];

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    public async ValueTask DisposeAsync() {
        if (!LiveSecretStores.IsLive) {
            return;
        }
        foreach ((string writtenService, string writtenName) in written) {
            ISecretStore store = await LiveSecretStores.OpenAsync(writtenService, CancellationToken.None);
            await store.DeleteAsync(writtenName, CancellationToken.None);
        }
    }

    [Fact]
    public async Task ShouldReadKey_WhenPythonKeyringWroteIt() {
        Assert.SkipUnless(LiveSecretStores.IsLive, LiveSecretStores.OffReason);
        ISecretStore store = await LiveSecretStores.OpenAsync(LiveSecretStores.PythonService, Token);
        written.Add((LiveSecretStores.PythonService, SecretFixtures.SecretName));

        string? read = await store.ReadAsync(SecretFixtures.SecretName, Token);

        Assert.Equal(LiveSecretStores.PythonValue, read);
    }

    [Fact]
    public async Task ShouldOpenOsStore_WhenSecretStoreEnvIsUnset() {
        Assert.SkipUnless(LiveSecretStores.IsLive, LiveSecretStores.OffReason);
        Hashtable environment = new() {
            [SecretServiceStore.BusVariable] = Environment.GetEnvironmentVariable(SecretServiceStore.BusVariable),
        };

        ISecretStore? store = await SecretStores.OpenAsync(environment, Token);

        Assert.IsType<SecretServiceStore>(store);
    }
}
