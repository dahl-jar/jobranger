using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Features.Profiles;
using Jobranger.Cli.Features.Rechecks;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using BudgetEntry = Jobranger.Cli.Features.Budget.Budget;
using ModelsEntry = Jobranger.Cli.Features.Models.Models;
using ProfilesEntry = Jobranger.Cli.Features.Profiles.Profiles;
using RechecksEntry = Jobranger.Cli.Features.Rechecks.Rechecks;
using RunsEntry = Jobranger.Cli.Features.Runs.Runs;

namespace Jobranger.Cli.Tests.Features.Rechecks;

[UnsupportedOSPlatform("windows")]
public sealed class RechecksTests : IDisposable {
    private const string fileTightenedEvent = "paths.private_file.tightened";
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

    private sealed class DeniedLogger : ILogger {
        public IDisposable? BeginScope<TState>(TState state)
            where TState : notnull => null;

        public bool IsEnabled(LogLevel logLevel) => true;

        public void Log<TState>(
            LogLevel logLevel, EventId eventId, TState state, Exception? exception, Func<TState, Exception?, string> formatter) {
            if (eventId.Name == fileTightenedEvent) {
                throw new UnauthorizedAccessException();
            }
        }
    }
}
