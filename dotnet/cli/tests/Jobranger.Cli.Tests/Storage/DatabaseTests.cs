using System.Diagnostics;
using System.Runtime.Versioning;
using Jobranger.Cli.Files;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Storage;

[UnsupportedOSPlatform("windows")]
public sealed class DatabaseTests : IDisposable {
    private const string schemaQuery =
        "SELECT type, name, tbl_name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY name";
    private const int pythonSchemaVersion = 2;

    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldCreatePrivateDatabase_WhenDirIsMissing() {
        string path = Path.Combine(temp.Path, "data", "jobranger", "jobranger.db");

        using SqliteConnection connection = Database.Open(path, NullLogger.Instance);

        UnixFileMode[] modes = [File.GetUnixFileMode(Path.GetDirectoryName(path)!), File.GetUnixFileMode(path)];
        Assert.Equal([FileModes.OwnerOnlyDir, FileModes.OwnerReadWrite], modes);
        connection.Dispose();
        File.SetUnixFileMode(path, FileModes.OwnerReadWrite | UnixFileMode.GroupRead | UnixFileMode.OtherRead);

        using SqliteConnection reopened = Database.Open(path, NullLogger.Instance);

        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }

    [Fact]
    public void ShouldRefuseOpen_WhenPathIsSymlink() {
        using TempDir outside = new();
        string target = outside.File("target.db");
        File.WriteAllText(target, "");
        string path = temp.File("jobranger.db");
        File.CreateSymbolicLink(path, target);

        PrivateFileException refused =
            Assert.Throws<PrivateFileException>(() => Database.Open(path, NullLogger.Instance));

        Assert.Equal("symbolic link", refused.Reason);
    }

    [Fact]
    public void ShouldKeepWriteLock_WhenSameProcessOpensDatabaseAgain() {
        string path = temp.File("jobranger.db");
        Database.Open(path, NullLogger.Instance).Dispose();
        using SqliteConnection holder = TestDatabase.OpenRaw(path);
        using SqliteTransaction held = holder.BeginTransaction(deferred: false);
        using SqliteConnection reopened = Database.Open(path, NullLogger.Instance);

        string refused = BeginImmediateInOtherProcess(path);

        Assert.Contains("database is locked", refused);
    }

    [Fact]
    public void ShouldCreateSameSchema_WhenComparedWithPythonDatabase() {
        using SqliteConnection python = TestDatabase.OpenRaw(TestDatabase.PythonDatabase());
        using SqliteConnection mine = TestDatabase.OpenRaw(temp.File("jobranger.db"));

        Migrations.Migrate(mine, [.. Migrations.All.Where(migration => migration.Version <= pythonSchemaVersion)]);

        Assert.Equal(TestDatabase.Rows(python, schemaQuery), TestDatabase.Rows(mine, schemaQuery));
    }

    private static string BeginImmediateInOtherProcess(string path) {
        using Process process = Process.Start(new ProcessStartInfo("sqlite3", [path, "BEGIN IMMEDIATE;"]) {
            RedirectStandardError = true,
        })!;
        string error = process.StandardError.ReadToEnd();
        process.WaitForExit();
        return error;
    }
}
