using Jobranger.Cli.Storage;

namespace Jobranger.Cli.Tests.Storage;

public sealed class StoredTimeTests {
    [Fact]
    public void ShouldWritePythonIsoTime_WhenTimeIsFormatted() {
        DateTimeOffset time = DateTimeOffset.Parse("2026-10-09T12:00:00+02:00", System.Globalization.CultureInfo.InvariantCulture);

        Assert.Equal("2026-10-09T10:00:00+00:00", StoredTime.Format(time));
    }
}
