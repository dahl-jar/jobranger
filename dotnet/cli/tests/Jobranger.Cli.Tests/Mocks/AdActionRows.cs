using System.Runtime.Versioning;
using Jobranger.Cli.Storage;
using Microsoft.Data.Sqlite;

namespace Jobranger.Cli.Tests.Mocks;

internal static class AdActionRows {
    public const string Applied = "applied";
    public const string Skipped = "skipped";
    public const string NotForMe = "not_for_me";
    public const string ShowAnyway = "show_anyway";

    private const string insertSql = "INSERT INTO ad_actions (ad_id, action, at) VALUES ($0, $1, $2)";

    [UnsupportedOSPlatform("windows")]
    public static void Add(SqliteConnection connection, string adId, string action) =>
        TestDatabase.Execute(connection, insertSql, adId, action, StoredTime.Format(AdFixtures.Now));
}
