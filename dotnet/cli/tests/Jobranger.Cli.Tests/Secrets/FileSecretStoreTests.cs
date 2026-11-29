using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Files;
using Jobranger.Cli.Secrets;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Secrets;

[UnsupportedOSPlatform("windows")]
public sealed class FileSecretStoreTests : IDisposable {
    private readonly TempDir temp = new();
    private readonly FileSecretStore file;

    public FileSecretStoreTests() {
        file = new FileSecretStore(temp.File(SecretFixtures.FileName), NullLogger.Instance);
    }

    public void Dispose() => temp.Dispose();

    [Theory]
    [InlineData($"{{\"{SecretFixtures.SecretName}\": \"{SecretFixtures.FileValue}\"", "not UTF-8 JSON")]
    [InlineData("[]", "not a JSON object of strings")]
    [InlineData($"{{\"{SecretFixtures.SecretName}\": 1234}}", "not a JSON object of strings")]
    [InlineData($"{{\"{SecretFixtures.SecretName}\": \"sk-fake-\u00ff-1234\"}}", "not UTF-8 JSON")]
    [InlineData($"{{\"{SecretFixtures.SecretName}\": \"\\ud800\"}}", "not UTF-8 JSON")]
    public void ShouldNameReason_WhenSecretsFileIsDamaged(string content, string reason) {
        File.WriteAllText(file.Path, content, Encoding.Latin1);

        PrivateFileException refused = Assert.Throws<PrivateFileException>(() => file.Load());

        Assert.Equal(reason, refused.Reason);
    }
}
