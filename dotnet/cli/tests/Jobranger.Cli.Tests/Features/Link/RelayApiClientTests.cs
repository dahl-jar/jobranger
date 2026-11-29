using System.IO.Pipelines;
using System.Net;
using Jobranger.Cli.Features.Link;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using NSec.Cryptography;

namespace Jobranger.Cli.Tests.Features.Link;

public sealed class RelayApiClientTests : IDisposable {
    private const int partialBodyBytes = 5;

    private static readonly TimeSpan requestDeadline = TimeSpan.FromSeconds(15);

    private readonly Key signing = Key.Create(SignatureAlgorithm.Ed25519);

    private static CancellationToken Token => TestContext.Current.CancellationToken;

    public void Dispose() => signing.Dispose();

    [Fact]
    public async Task ShouldThrowUnavailable_WhenBodyStallsPastDeadline() {
        FakeTimeProvider time = new();
        StalledBodyHandler stall = new();
        using HttpClient stalled = new(stall);
        RelayApiClient waiting = new(stalled, FakeRelay.Address, time);
        Task<PairingStart> started = waiting.StartPairingAsync(signing, Token).WaitAsync(TestWaits.Step, Token);
        await stall.BodyRead.WaitAsync(TestWaits.Step, Token);

        time.Advance(requestDeadline);

        await Assert.ThrowsAsync<RelayUnavailableException>(() => started);
    }

    private sealed class StalledBodyHandler : HttpMessageHandler {
        private readonly Pipe pipe =
            new(new PipeOptions(pauseWriterThreshold: partialBodyBytes, resumeWriterThreshold: partialBodyBytes));

        public StalledBodyHandler() {
            BodyRead = pipe.Writer.WriteAsync(new byte[partialBodyBytes]).AsTask();
        }

        public Task BodyRead { get; }

        protected override Task<HttpResponseMessage> SendAsync(
            HttpRequestMessage request, CancellationToken cancellationToken) =>
            Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK) { Content = new StreamContent(pipe.Reader.AsStream()) });
    }
}
