using System.Collections.Concurrent;
using System.Net;
using System.Net.Sockets;

namespace Jobranger.Cli.Tests.Mocks;

internal sealed class FakeHub : IAsyncDisposable {
    private readonly TcpListener listener = new(IPAddress.Loopback, 0);
    private readonly ConcurrentQueue<TcpClient> clients = [];
    private readonly CancellationTokenSource stop = new();
    private readonly Task accepting;

    private FakeHub() {
        listener.Start();
        accepting = AcceptAsync();
    }

    public Uri Address => new($"http://127.0.0.1:{((IPEndPoint)listener.LocalEndpoint).Port}/");

    public static FakeHub Start() => new();

    public async ValueTask DisposeAsync() {
        await stop.CancelAsync();
        await accepting;
        listener.Stop();
        foreach (TcpClient client in clients) {
            client.Close();
        }
        listener.Dispose();
        stop.Dispose();
    }

    private async Task AcceptAsync() {
        try {
            while (true) {
                clients.Enqueue(await listener.AcceptTcpClientAsync(stop.Token));
            }
        } catch (Exception error) when (error is IOException or SocketException or OperationCanceledException or ObjectDisposedException) {
        }
    }
}
