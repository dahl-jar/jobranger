using Jobranger.Cli.Storage;
using Microsoft.Data.Sqlite;

namespace Jobranger.Cli.Features.Ads;

internal sealed partial class AdStore {
    private const string actionsSql = "SELECT ad_id, action FROM ad_actions";

    private static readonly AdAction[] exclusiveActions = [AdAction.Applied, AdAction.Skipped, AdAction.NotForMe];

    private static readonly Dictionary<AdAction, string> actionNames = new() {
        [AdAction.Applied] = "applied",
        [AdAction.Skipped] = "skipped",
        [AdAction.NotForMe] = "not_for_me",
        [AdAction.ShowAnyway] = "show_anyway",
    };

    private static readonly Dictionary<string, AdAction> actionsByName =
        actionNames.ToDictionary(pair => pair.Value, pair => pair.Key, StringComparer.Ordinal);

    public IReadOnlyDictionary<string, IReadOnlySet<AdAction>> Actions() {
        using SqliteCommand command = SqlCommands.Create(connection, null, actionsSql);
        using SqliteDataReader reader = command.ExecuteReader();
        Dictionary<string, HashSet<AdAction>> found = new(StringComparer.Ordinal);
        while (reader.Read()) {
            string adId = reader.GetString(0);
            if (!found.TryGetValue(adId, out HashSet<AdAction>? marks)) {
                marks = [];
                found[adId] = marks;
            }
            marks.Add(actionsByName[reader.GetString(1)]);
        }
        return found.ToDictionary(pair => pair.Key, pair => (IReadOnlySet<AdAction>)pair.Value, StringComparer.Ordinal);
    }

    public IReadOnlySet<string> ShownAnyway() => ShownAnyway(Actions());

    public IReadOnlyList<Ad> KeepReportable(IReadOnlyList<Ad> ads, Func<Ad, bool> isReportable) {
        IReadOnlyDictionary<string, IReadOnlySet<AdAction>> actions = Actions();
        HashSet<string> shown = ShownAnyway(actions);
        return [.. ads.Where(ad => !IsDismissed(actions, ad.Id) && (shown.Contains(ad.Id) || isReportable(ad)))];
    }

    private static AdAction? YourAction(IReadOnlyDictionary<string, IReadOnlySet<AdAction>> actions, string adId) =>
        actions.TryGetValue(adId, out IReadOnlySet<AdAction>? marks)
            ? exclusiveActions.Where(marks.Contains).Cast<AdAction?>().FirstOrDefault()
            : null;

    private static bool IsDismissed(IReadOnlyDictionary<string, IReadOnlySet<AdAction>> actions, string adId) =>
        YourAction(actions, adId) is not null;

    private static HashSet<string> ShownAnyway(IReadOnlyDictionary<string, IReadOnlySet<AdAction>> actions) =>
        actions.Where(pair => pair.Value.Contains(AdAction.ShowAnyway)).Select(pair => pair.Key)
            .ToHashSet(StringComparer.Ordinal);
}
