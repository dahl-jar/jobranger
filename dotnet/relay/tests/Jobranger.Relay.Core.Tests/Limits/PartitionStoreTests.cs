using System.Threading.RateLimiting;
using Jobranger.Relay.Core.Limits;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Limits;

public sealed class PartitionStoreTests : IDisposable {
    private const int cap = 2;
    private const int permits = 2;
    private const int floodSize = 100;

    private const int shards = 4;
    private const int sampleClients = 64;

    private static readonly TimeSpan window = TimeSpan.FromSeconds(60);
    private static readonly byte[] keyOne = Enumerable.Repeat((byte)1, 32).ToArray();
    private static readonly byte[] keyTwo = Enumerable.Repeat((byte)2, 32).ToArray();

    private readonly FakeTimeProvider time = new();
    private readonly PartitionStore store;

    public PartitionStoreTests() {
        store = new PartitionStore(() => new WindowLimiter(permits, window, time), cap, time, overflowShards: 1, shardKey: keyOne);
    }

    [Fact]
    public void ShouldKeepLivePartitionsAtCapDuringFlood() {
        Acquired("client-a");
        Acquired("client-b");
        Flood();

        (int, bool, bool) outcome = (store.LiveCount, Acquired("client-a"), Acquired("overflow-three"));

        Assert.Equal((cap, true, false), outcome);
    }

    [Fact]
    public void ShouldKeepActivePartitionAcrossSweep() {
        Acquired("client-a");
        Acquired("client-a");
        time.Advance(TimeSpan.FromSeconds(1));
        Acquired("client-b");

        bool granted = Acquired("client-a");

        Assert.False(granted);
    }

    [Fact]
    public void ShouldPickShardsByKey() {
        using PartitionStore first = Sharded(keyOne);
        using PartitionStore second = Sharded(keyTwo);

        int differing = Enumerable.Range(0, sampleClients).Count(client => first.ShardOf($"c{client}") != second.ShardOf($"c{client}"));

        Assert.NotEqual(0, differing);
    }

    public void Dispose() => store.Dispose();

    private PartitionStore Sharded(byte[] key) =>
        new(() => new WindowLimiter(1, window, time), 1, time, overflowShards: shards, shardKey: key);

    private void Flood() {
        for (int client = 0; client < floodSize; client++) {
            Acquired($"flood-{client}");
        }
    }

    private bool Acquired(string key) {
        using RateLimitLease lease = store.AttemptAcquire(key);
        return lease.IsAcquired;
    }
}
