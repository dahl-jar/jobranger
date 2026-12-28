using Jobranger.Cli.Secrets;

namespace Jobranger.Cli.Tests;

public sealed class TestIsolationTests {
    [Fact]
    public void ShouldForceFileSecretStore_WhenAssemblyStarts() {
        string? store = Environment.GetEnvironmentVariable(SecretStores.SelectVariable);

        Assert.Equal(SecretStores.FileOnly, store);
    }
}
