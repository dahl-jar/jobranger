using System.Runtime.Versioning;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Matching;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using MatchingEntry = Jobranger.Cli.Features.Matching.Matching;

namespace Jobranger.Cli.Tests.Features.Matching;

[UnsupportedOSPlatform("windows")]
public sealed class GuidanceTests : IDisposable {
    private const int limit = 12_000;

    private static readonly GuidanceText saved = new(MatchingFixtures.Guidance);

    private readonly TempDir temp = new();
    private readonly string path;

    public GuidanceTests() {
        path = Path.Combine(temp.Path, "config", "guidance.md");
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldKeepSavedGuidance_WhenNewTextIsOverLimit() {
        MatchingEntry.SaveGuidance(path, MatchingFixtures.Guidance, NullLogger.Instance);

        Assert.Throws<ConfigInvalidException>(
            () => MatchingEntry.SaveGuidance(path, new string('x', limit + 1), NullLogger.Instance));

        Assert.Equal(saved, MatchingEntry.LoadGuidance(path));
    }

    [Fact]
    public void ShouldWriteGuidanceFilePrivate_WhenSaved() {
        MatchingEntry.SaveGuidance(path, MatchingFixtures.Guidance, NullLogger.Instance);

        Assert.Equal(UnixFileMode.UserRead | UnixFileMode.UserWrite, File.GetUnixFileMode(path));
    }

    [Fact]
    public void ShouldWriteGuidanceFilePrivate_WhenReset() {
        MatchingEntry.ResetGuidance(path, NullLogger.Instance);

        Assert.Equal(UnixFileMode.UserRead | UnixFileMode.UserWrite, File.GetUnixFileMode(path));
    }
}
