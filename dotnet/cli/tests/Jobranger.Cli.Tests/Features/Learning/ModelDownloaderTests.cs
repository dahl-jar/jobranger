using System.Security.Cryptography;
using Jobranger.Cli.Features.Learning;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Features.Learning;

public sealed class ModelDownloaderTests : IDisposable {
    private static readonly Uri url = new("https://models.example.test/model.onnx");
    private static readonly byte[] body = [1, 2, 3, 4];
    private static readonly ModelFile file =
        new("model.onnx", url, Convert.ToHexStringLower(SHA256.HashData(body)), body.Length);

    private static readonly TimeSpan idleTimeout = TimeSpan.FromMilliseconds(200);

    private readonly DirectoryInfo folder = Directory.CreateTempSubdirectory("jobranger-models-");

    public void Dispose() => folder.Delete(recursive: true);

    [Fact]
    public async Task ShouldDeleteDownload_WhenHashDiffers() {
        byte[] other = [4, 3, 2, 1];
        using HttpClient http = Serving(other);
        ModelDownloader downloader = Downloader(http);

        await Assert.ThrowsAsync<ModelHashException>(
            () => downloader.EnsureAsync(TestContext.Current.CancellationToken));

        Assert.Empty(folder.GetFiles());
    }

    [Fact]
    public async Task ShouldStopDownload_WhenBodyExceedsPinnedSize() {
        byte[] larger = [.. body, 5];
        using HttpClient http = Serving(larger);
        ModelDownloader downloader = Downloader(http);

        await Assert.ThrowsAsync<InvalidDataException>(
            () => downloader.EnsureAsync(TestContext.Current.CancellationToken));

        Assert.Empty(folder.GetFiles());
    }

    private static HttpClient Serving(byte[] content) =>
        new(new FakeHttpHandler(new Dictionary<Uri, byte[]> { [url] = content }));

    private ModelDownloader Downloader(HttpClient http) =>
        new(http, folder.FullName, [file], idleTimeout, new FakeTimeProvider());
}
