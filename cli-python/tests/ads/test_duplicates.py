from __future__ import annotations

from factories import make_ad

from jobranger.ads.duplicates import (
    VACANCY_JACCARD_THRESHOLD,
    companies_match,
    is_same_vacancy,
    shingle_jaccard,
    split_reported,
)

TEXT = (
    "vi søker en utvikler som vil bygge tjenester for kundene våre i et team med "
    "erfarne kolleger der du får ansvar for backend og integrasjoner mot andre "
    "systemer og jobber tett med produkt og design for å levere løsninger som "
    "brukes av mange hver dag og du lærer mye om skyplattform drift og kvalitet "
    "gjennom kodegjennomgang testing og kontinuerlig leveranse til produksjon"
)
WORDS = TEXT.split()


def _with_words(replacements: dict[int, str]) -> str:
    return " ".join(replacements.get(index, word) for index, word in enumerate(WORDS))


def test_should_match_same_vacancy_by_company_subset_and_title() -> None:
    finn = make_ad(id="finn:1", company="Org One AS", title="Utvikler", location="Oslo")
    nav = make_ad(
        id="nav:1", company="IT, Org One", title="Utvikler", location="Oslo, Oslo"
    )

    assert is_same_vacancy(finn, nav)

    description_finn = make_ad(
        id="finn:1", title="Graduate developer", description=TEXT
    )
    description_linkedin = make_ad(
        id="linkedin:1",
        company="Org One",
        title="Turn code into impact",
        description=_with_words({len(WORDS) - 1: "drift"}),
    )

    assert shingle_jaccard(
        description_finn.description, description_linkedin.description
    ) >= (VACANCY_JACCARD_THRESHOLD)
    assert is_same_vacancy(description_finn, description_linkedin)

    no_location = make_ad(id="finn:1", title="Utvikler", location="")
    with_location = make_ad(
        id="nav:1", title="Utvikler", location="Oslo", company="IT, Org One"
    )

    assert is_same_vacancy(no_location, with_location)


def test_should_keep_different_roles_with_similar_text_apart() -> None:
    ios = make_ad(id="finn:1", title="iOS Developer", description=TEXT)
    android = make_ad(
        id="finn:2",
        title="Android Developer",
        description=_with_words({10: "android", 40: "kotlin"}),
    )

    assert shingle_jaccard(ios.description, android.description) < (
        VACANCY_JACCARD_THRESHOLD
    )
    assert not is_same_vacancy(ios, android)

    near = make_ad(
        id="finn:2", title="Android Developer", description=_with_words({30: "android"})
    )

    similarity = shingle_jaccard(ios.description, near.description)

    assert 0.8 <= similarity < VACANCY_JACCARD_THRESHOLD
    assert not is_same_vacancy(ios, near)

    short = "Bygg tjenester i Java og Kotlin for kundene våre."
    short_left = make_ad(id="finn:1", title="Backend", description=short)
    short_right = make_ad(id="nav:1", title="Frontend", description=short)

    assert not is_same_vacancy(short_left, short_right)

    other_left = make_ad(id="finn:1", company="Org One AS", description=TEXT)
    other_right = make_ad(id="finn:2", company="Org Two AS", description=TEXT)

    assert not is_same_vacancy(other_left, other_right)


def test_should_not_match_agency_with_ad_posted_via_it() -> None:
    assert not companies_match("Agency AS", "Org One via Agency AS")
    assert companies_match("Org One Services", "IT, Org One")
    assert companies_match("Org One avd Bergen", "Org One avd Oslo")


def test_should_split_out_twins_of_reported_jobs() -> None:
    reported = make_ad(id="finn:1", company="Org One AS", title="Utvikler")
    twin = make_ad(id="nav:9", company="IT, Org One", title="Utvikler")
    fresh = make_ad(id="nav:10", company="Org Two AS", title="Utvikler")

    remaining, covered = split_reported([twin, fresh], [reported])

    assert [ad.id for ad in remaining] == [fresh.id]
    assert covered == [twin.id]
