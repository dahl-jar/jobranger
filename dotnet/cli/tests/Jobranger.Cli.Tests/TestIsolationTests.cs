using Jobranger.Cli.Secrets;

namespace Jobranger.Cli.Tests;

public sealed class TestIsolationTests(TestIsolation isolation) {
    [Theory]
    [InlineData("HOME")]
    [InlineData("XDG_CONFIG_HOME")]
    [InlineData("XDG_DATA_HOME")]
    [InlineData("XDG_STATE_HOME")]
    [InlineData("XDG_CACHE_HOME")]
    [InlineData("JOBRANGER_CONFIG_DIR")]
    [InlineData("JOBRANGER_DATA_DIR")]
    [InlineData("JOBRANGER_STATE_DIR")]
    public void ShouldPointUserDirectoriesAtTempRoot_WhenAssemblyStarts(string name) {
        string? directory = Environment.GetEnvironmentVariable(name);

        Assert.NotNull(directory);
        Assert.StartsWith(isolation.Root + Path.DirectorySeparatorChar, directory, StringComparison.Ordinal);
        Assert.True(Directory.Exists(directory));
    }

    [Fact]
    public void ShouldForceFileSecretStore_WhenAssemblyStarts() {
        string? store = Environment.GetEnvironmentVariable(SecretStores.SelectVariable);

        Assert.Equal(SecretStores.FileOnly, store);
    }
}
