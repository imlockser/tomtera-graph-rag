import re
from collections.abc import Iterable
from pathlib import Path
from typing import Literal, TypedDict

from rdflib import Graph, URIRef
from rdflib import Literal as RDFLiteral
from rdflib.namespace import DCTERMS, OWL, RDF, RDFS, SKOS
from rdflib.term import Node


class Predicate(TypedDict):
    iri: str
    label: str


class Entity(TypedDict):
    iri: str
    label: str
    type: Literal["class", "individual"]
    aliases: list[str]
    outgoing_predicates: list[Predicate]
    incoming_predicates: list[Predicate]


def label(graph: Graph, iri: URIRef) -> str:
    labels = sorted(
        (
            value
            for value in graph.objects(iri, RDFS.label)
            if isinstance(value, RDFLiteral)
        ),
        key=lambda value: (
            value.language != "en",
            value.language is not None,
            str(value),
        ),
    )
    if labels:
        return str(labels[0])
    name = str(iri).rsplit("#", 1)[-1].rsplit("/", 1)[-1].rsplit(":", 1)[-1]
    return re.sub(r"(?<=[a-z0-9])(?=[A-Z])", " ", name.replace("_", " "))


def predicates(graph: Graph, values: Iterable[Node]) -> list[Predicate]:
    return [
        {"iri": str(iri), "label": label(graph, iri)}
        for iri in sorted({value for value in values if isinstance(value, URIRef)})
    ]


def read_entities(path: Path) -> list[tuple[Entity, str]]:
    graph = Graph().parse(path, format="turtle")
    classes = set(graph.subjects(RDF.type, OWL.Class)) | set(
        graph.subjects(RDF.type, RDFS.Class)
    )
    individuals = set(graph.subjects(RDF.type, OWL.NamedIndividual))
    entities = []
    for iri in sorted(
        item for item in classes | individuals if isinstance(item, URIRef)
    ):
        name = label(graph, iri)
        aliases = {
            str(value)
            for prop in (RDFS.label, SKOS.altLabel)
            for value in graph.objects(iri, prop)
            if isinstance(value, RDFLiteral)
        } - {name}
        entity: Entity = {
            "iri": str(iri),
            "label": name,
            "type": "class" if iri in classes else "individual",
            "aliases": sorted(aliases),
            "outgoing_predicates": predicates(graph, graph.predicates(subject=iri)),
            "incoming_predicates": predicates(graph, graph.predicates(object=iri)),
        }
        descriptions = {
            str(value)
            for prop in (RDFS.comment, SKOS.definition, DCTERMS.description)
            for value in graph.objects(iri, prop)
            if isinstance(value, RDFLiteral)
        }
        outgoing = {
            f"{label(graph, prop)}: {label(graph, target)}"
            for prop, target in graph.predicate_objects(iri)
            if isinstance(prop, URIRef)
            and isinstance(target, URIRef)
            and (
                target in classes | individuals
                or (prop == RDF.type and target != OWL.NamedIndividual)
            )
        }
        incoming = {
            f"{label(graph, source)} {label(graph, prop)} {name}"
            for source, prop in graph.subject_predicates(iri)
            if isinstance(prop, URIRef)
            and isinstance(source, URIRef)
            and source in classes | individuals
        }
        text = "\n".join(
            [
                f"{name} ({entity['type']})",
                *entity["aliases"],
                *sorted(descriptions),
                *sorted(outgoing),
                *sorted(incoming),
            ]
        )
        entities.append((entity, text))

    return entities
