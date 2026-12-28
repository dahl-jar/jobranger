using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;
using RechecksEntry = Jobranger.Cli.Features.Rechecks.Rechecks;

namespace Jobranger.Cli.Tests.Features.Rechecks;

[UnsupportedOSPlatform("windows")]
public sealed class RechecksTests : IDisposable {
    private readonly TempDir temp = new();
    private readonly Hashtable environment;
    private readonly Paths paths;
    private readonly RechecksEntry rechecks;

    public RechecksTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
        rechecks = new RechecksEntry(paths, AdFixtures.Clock(), NullLogger.Instance);
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldKeepDocuments_WhenAboutIsSaved() {
        ProfilesEntry.SaveContext(
            paths.ContextPath(), new UserContext { Docs = [ContextFixtures.Doc] }, NullLogger.Instance);

        rechecks.SaveAbout(ContextFixtures.About);

        UserContext saved = ProfilesEntry.LoadContext(paths.ContextPath());
        Assert.Equal(ContextFixtures.About, saved.About);
        Assert.Equal(ContextFixtures.Doc, Assert.Single(saved.Docs));
    }
}
