using System.Runtime.Versioning;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Storage;

[UnsupportedOSPlatform("windows")]
public sealed class MigrationsTests : IDisposable {
    private const int openers = 3;

    private static readonly Migration first = new(1, ["CREATE TABLE state (key TEXT PRIMARY KEY, value TEXT)"]);
    private static readonly Migration second = new(2, ["CREATE TABLE extra (id INTEGER PRIMARY KEY)"]);

    private readonly TempDir temp = new();
    private readonly SqliteConnection connection;

    public MigrationsTests() {
        connection = TestDatabase.OpenRaw(temp.File("db.sqlite"));
    }

    public void Dispose() {
        connection.Dispose();
        temp.Dispose();
    }

    [Fact]
    public void ShouldRollBackWholeMigration_WhenStatementFails() {
        Migrations.Migrate(connection, [first]);
        Migration broken = new(2, ["CREATE TABLE half (id INTEGER PRIMARY KEY)", "CREATE TABLE (oops"]);

        MigrationException failed =
            Assert.Throws<MigrationException>(() => Migrations.Migrate(connection, [first, broken]));

        Assert.Equal((false, 1, "migration 2 failed and was rolled back"),
            (Tables().Contains("half"), Migrations.CurrentVersion(connection), failed.Message));
    }

    [Fact]
    public void ShouldBackfillFirstClassification_WhenUpgradingFromVersionOne() {
        Migrations.Migrate(connection, [Migrations.All[0]]);
        TestDatabase.Execute(connection,
            "INSERT INTO ads (id, source, source_id, title, company, url, dedup_key, first_seen, label, "
            + "classified_at, label_attempts) VALUES "
            + "('a', 'finn', '1', 't', 'c', 'u', 'k', 'seen-a', 'junior', 'checked-a', 2), "
            + "('b', 'finn', '2', 't', 'c', 'u', 'k', 'seen-b', 'junior', NULL, 2), "
            + "('c', 'finn', '3', 't', 'c', 'u', 'k', 'seen-c', NULL, NULL, 2), "
            + "('d', 'finn', '4', 't', 'c', 'u', 'k', 'seen-d', 'error', NULL, 2)");

        Migrations.Migrate(connection, Migrations.All);

        Assert.Equal(["a|checked-a|0", "b|seen-b|0", "c|NULL|2", "d|seen-d|2"],
            TestDatabase.Rows(connection, "SELECT id, first_classified_at, label_attempts FROM ads ORDER BY id"));
    }

    private List<string> Tables() => TestDatabase.Rows(connection, "SELECT name FROM sqlite_master WHERE type = 'table'");
}
