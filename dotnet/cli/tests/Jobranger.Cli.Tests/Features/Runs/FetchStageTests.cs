using Jobranger.Cli.Features.Runs;
using Jobranger.Cli.Features.Sources;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Testing;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.FakeSiteHandler;
using static Jobranger.Cli.Tests.Mocks.SourceFixtures;

namespace Jobranger.Cli.Tests.Features.Runs;

public sealed class FetchStageTests {
    private static readonly TimeSpan stageLimit = TimeSpan.FromSeconds(10);
    private readonly FakeTimeProvider time = new(RunStarted);
    private readonly RecordingRunEvents events = new();
    [Fact]
    public async Task ShouldWritePartialBatch_WhenDeadlinePasses() {
        ScriptedSource stalled = ScriptedSource.Stalled("nav", Batch("nav", "1"));
        RecordingBatchWriter writer = new();
        FakeLogger logger = new();

        Task<FetchTally> running = Stage().RunAsync(
            [stalled], Context(new FakeSiteHandler(_ => Body("")), logger: logger), writer, CancellationToken.None);
        await stalled.Started.Task.WaitAsync(stageLimit, TestContext.Current.CancellationToken);
        time.Advance(SourceDeadline.For("nav"));
        FetchTally tally = await running.WaitAsync(stageLimit, TestContext.Current.CancellationToken);

        Assert.Equal(
            (false, "nav", "nav:1", "source.deadline_passed"),
            (tally.Cancelled, string.Join(',', tally.Failed), writer.Ids, Events(logger)));
    }

    private FetchStage Stage() => new(time, events);

    private static SourceBatch Batch(string source, params string[] ids) => new() {
        Source = source,
        Listings = [.. ids.Select(id => FinnListing(id) with { Id = $"{source}:{id}", Source = source })],
        SeenIds = new HashSet<string>(ids, StringComparer.Ordinal),
    };
}
