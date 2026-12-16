from pandas import DataFrame

DATASET_NAME = "tomtera-graphrag-v1"
DATASET_NAMES = (DATASET_NAME, "tomtera-graphrag-v2")

ONTOLOGY = "services/ingest/history_of_medicine_v2.ttl"
MED = "urn:webprotege:ontology:41381ddd-22ed-4cfc-b653-5453ffd329d3#"
WP = "http://webprotege.stanford.edu/"

ENTITY_SEARCH = "mcp-search_entities"
GRAPH_QUERY = "mcp-query_graph"
CHUNK_SEARCH = "mcp-search_chunks"

TOOL_PATHS = {
    "vector_only": (CHUNK_SEARCH,),
    "graph_only": (GRAPH_QUERY,),
    "vector_to_graph": (ENTITY_SEARCH, GRAPH_QUERY),
    "graph_to_vector": (GRAPH_QUERY, CHUNK_SEARCH),
}


def pdf(document_id: str, title: str, *pages: int) -> dict:
    return {"document_id": document_id, "title": title, "pages": list(pages)}


def case(
    scenario: str,
    question: str,
    facts: list[str],
    *,
    source: dict | None = None,
    entities: tuple[str, ...] = (),
    tools: tuple[str, ...] | None = None,
) -> dict:
    sources = []
    if scenario != "vector_only":
        sources.append({"ontology": ONTOLOGY})
    if source is not None:
        sources.append(source)
    return {
        "inputs": {"question": question},
        "expectations": {
            "scenario": scenario,
            "expected_facts": facts,
            "expected_sources": sources,
            "expected_entities": list(entities),
            "expected_tool_calls": [
                {"name": name} for name in tools or TOOL_PATHS[scenario]
            ],
            "expected_chart_count": 0,
        },
    }


RECORDS = [
    case(
        "vector_only",
        "Which two organizations helped launch Calgary's history of medicine program? "
        "Can you cite the article that looks back on its first 50 years?",
        [
            "The Jason A. Hannah Foundation (now Associated Medical Services) helped establish the program.",
            "The Alberta Medical Foundation also helped establish it.",
        ],
        source=pdf(
            "a2545770-03f6-5db6-beb4-b55a08b38f79",
            "Making Medical History Relevant to Medical Students: The First Fifty Years "
            "of the Calgary History of Medicine Program and History of Medicine Days Conferences",
            2,
        ),
    ),
    case(
        "vector_only",
        "In the table in What Ancient Egyptian Medicine Can Teach Us, who translated the Edwin Smith "
        "Papyrus and when? What area of medicine does the table associate with the Kahun Papyrus?",
        [
            "James Henry Breasted translated the Edwin Smith Papyrus in 1930, according to Table 1.",
            "The table lists obstetrics and gynecology as the Kahun Papyrus's specialty.",
        ],
        source=pdf(
            "c7fd5b61-734c-5402-9d61-12381cba18b1",
            "What Ancient Egyptian Medicine Can Teach Us",
            2,
        ),
    ),
    case(
        "vector_only",
        "When was London's Company of Surgeons founded, and when did it receive its royal charter? "
        "I'd like a source on the history of surgical training in the UK.",
        [
            "The Company of Surgeons formed in 1745.",
            "It received a royal charter in 1800 and became the Royal College of Surgeons.",
        ],
        source=pdf(
            "20ac3373-ab8f-5c92-a89e-3e13cf031dca",
            "The history of surgery and surgical training in the UK",
            1,
            2,
        ),
    ),
    case(
        "vector_only",
        "Which three schools of fifth-century BCE Greek medicine does Miguel Faria mention "
        "in his review of Plinio Prioreschi's book?",
        [
            "The three schools named in the review are Cos (Kos), Cnidus (Knidos), and Sicily."
        ],
        source=pdf(
            "7c6f339c-e692-582a-b313-768fc190c3e5",
            "A journey through time to ancient Greek medicine with medical historian and classical scholar "
            "Plinio Prioreschi, MD, PhD",
            2,
            3,
        ),
    ),
    case(
        "vector_only",
        "Who founded each of the three surgical schools at the University of Vienna, and when?",
        [
            "The first school was founded by Vinzenz von Kern in 1805.",
            "The second school was founded by Theodor Billroth in 1867.",
            "The third school was founded by Jan Navratil in 1967.",
        ],
        source=pdf(
            "57c8def6-752f-5efd-ad1e-9306a19cb69e",
            "History of surgery at the University of Vienna: The three surgical schools",
            1,
            2,
        ),
    ),
    case(
        "graph_only",
        "Which medical traditions are listed directly under Ancient and pre-modern medicine "
        "in our history of medicine reference?",
        [
            "The direct traditions are Ancient Greek, Ancient Roman, and Ancient Egyptian medicine."
        ],
        entities=(
            WP + "RDaSTQBFAMIXbhJAaztcjNF",
            WP + "Rb6eFTjVU4wOqVrOmv9a5LK",
            WP + "R29YJdLxGXMATNLpZZ1KFvH",
            WP + "RMNwEN4fB9kg8G1bDZk3Dp3",
        ),
    ),
    case(
        "graph_only",
        "Who discovered penicillin, in what year, and who is credited with developing it afterward?",
        [
            "Alexander Fleming is the participant in the discovery of penicillin in 1928.",
            "Howard Florey and Ernst Chain are participants in the later development of penicillin.",
        ],
        entities=(
            MED + "DiscoveryOfPenicillin",
            MED + "DevelopmentOfPenicillin",
            WP + "Rm1BdOKF3DzuOMQMiNjaVwo",
            MED + "HowardFlorey",
            MED + "ErnstChain",
        ),
    ),
    case(
        "graph_only",
        "What date range does our history of medicine reference give for Renaissance medicine, "
        "and what larger era does it place it in?",
        [
            "Renaissance medicine spans 1400–1699 in the ontology and is a subperiod of the Modern era of medicine."
        ],
        entities=(WP + "R4qOaNl1pfPfqDnhAOiuq1p", WP + "RLFBqq5D0Vk68WVFzrLmGGe"),
    ),
    case(
        "graph_only",
        "What did Mary Wortley Montagu, Benjamin Jesty, and Edward Jenner each contribute "
        "to the history of smallpox prevention, and in what order did those events happen?",
        [
            "1721: Mary Wortley Montagu promotes variolation in Europe.",
            "1774: Benjamin Jesty's cowpox vaccination.",
            "1796: Edward Jenner's smallpox vaccination experiment.",
        ],
        entities=(
            WP + "RoCpelg33TXlDPT4Z1kLNUu",
            MED + "MaryWortleyMontagu",
            MED + "MontaguVariolation1721",
            MED + "BenjaminJesty",
            MED + "JestyCowpox1774",
            WP + "RVopWDsmnO8vtcUUvWgJO9Y",
            MED + "JennerVaccination1796",
        ),
    ),
    case(
        "graph_only",
        "Which institute is named after Louis Pasteur, and when was it officially inaugurated?",
        [
            "Louis Pasteur is linked to the Institut Pasteur, whose inauguration is dated 1888."
        ],
        entities=(
            WP + "RaPOS6Heaih3BBpYgzUqxwd",
            MED + "InstitutPasteur",
            MED + "InstitutPasteurInauguration",
        ),
    ),
    case(
        "vector_to_graph",
        "I came across a book referred to simply as Fabrica. What's its full title, who wrote it, "
        "when was it published, and what is it about?",
        [
            "Fabrica resolves to the book De humani corporis fabrica.",
            "Its author was Andreas Vesalius, its publication year was 1543, and its subject was human anatomy.",
        ],
        entities=(
            MED + "DeHumaniCorporisFabrica",
            WP + "RB5UMI4TZD1jia4bODU26pU",
            WP + "ReVqcVWTV5Bb0UdlNwVgJba",
        ),
    ),
    case(
        "vector_to_graph",
        "What collection of writings is associated with Hippocrates of Kos, and which medical tradition "
        "does it belong to? Is it accurate to call him its sole author?",
        [
            "Hippocrates is associated with the Hippocratic Corpus and Ancient Greek medicine.",
            "The Corpus is a collection from multiple authors and periods. The graph does not assert sole authorship.",
        ],
        entities=(
            WP + "RrbplD8pbGVwCmpsmLUDieI",
            WP + "R7E7cLYC8aWIb64KAEMsJfc",
            WP + "Rb6eFTjVU4wOqVrOmv9a5LK",
        ),
    ),
    case(
        "vector_to_graph",
        "What is the French name of the Pasteur Institute, and which period of medical history "
        "does its opening fall under in our reference?",
        [
            "The institution is Institut Pasteur.",
            "Its inauguration is linked to Nineteenth-century medicine.",
        ],
        entities=(
            MED + "InstitutPasteur",
            MED + "InstitutPasteurInauguration",
            WP + "R266tElyppXfzNgZ19sI94Y",
        ),
    ),
    case(
        "vector_to_graph",
        "When our reference says Greek medicine, does it mean a medical tradition or a historical period? "
        "What broader category does it fall under?",
        [
            "Greek_Medicine resolves to Ancient Greek medicine, a MedicalTradition.",
            "Its skos:broader target is Ancient and pre-modern medicine.",
        ],
        entities=(
            WP + "Rb6eFTjVU4wOqVrOmv9a5LK",
            MED + "MedicalTradition",
            WP + "RDaSTQBFAMIXbhJAaztcjNF",
        ),
    ),
    case(
        "vector_to_graph",
        "There's an old review of a book on the early history of Roentgen rays. "
        "What is the full name of the scientist it discusses, when did he discover those rays, "
        "and which medical specialty does our reference associate with the discovery?",
        [
            "The review is about Wilhelm Conrad Rontgen, canonically labeled Wilhelm Conrad Röntgen in the graph.",
            "The graph dates the discovery of X-rays to 1895 and links the event to Radiology.",
        ],
        source=pdf(
            "4f5bd962-7536-5529-980b-0e2821753f4b",
            "Wilhelm Conrad Rontgen and the Early History of the Roentgen Rays",
            1,
        ),
        entities=(
            WP + "Rdzxi9MyDGsdehMuk6uk2fj",
            MED + "DiscoveryOfXRays",
            WP + "Rt1tEa1iE2BxtBdrIAoABXH",
        ),
        tools=(CHUNK_SEARCH, GRAPH_QUERY),
    ),
    case(
        "graph_to_vector",
        "What's the collection of medical writings associated with Hippocrates? "
        "In the article about the origins of urology in that collection, who is supposed to do the cutting for stones?",
        [
            "The graph associates Hippocrates with the Hippocratic Corpus.",
            "In the quotation discussed in the article, the oath leaves cutting for the stone to practitioners of that craft.",
        ],
        source=pdf(
            "1773aab2-936c-554d-84ab-004282ceb6cd",
            "“I will not cut, even for the stone”: origins of urology in the hippocratic collection",
            1,
            2,
        ),
        entities=(WP + "RrbplD8pbGVwCmpsmLUDieI", WP + "R7E7cLYC8aWIb64KAEMsJfc"),
    ),
    case(
        "graph_to_vector",
        "What's the title and first publication year of the anatomy book featured in our account of "
        "Renaissance medicine? How many copies of its 1555 edition did the census find in university "
        "and institutional libraries?",
        [
            "The graph records the publication of De humani corporis fabrica in 1543.",
            "The census found 113 copies of the 1555 edition in university and institutional libraries.",
        ],
        source=pdf(
            "101bbf51-9bb6-5dc2-9406-ad884ea59dc1",
            "A census of the edition of 1555 of Andreas Vesalius' De Humani Corporis Fabrica",
            1,
        ),
        entities=(
            WP + "R4qOaNl1pfPfqDnhAOiuq1p",
            MED + "PublicationOfFabrica",
            MED + "DeHumaniCorporisFabrica",
        ),
    ),
    case(
        "graph_to_vector",
        "Who is credited with originally discovering penicillin? According to the biography "
        "of that scientist, where and when was he born?",
        [
            "The graph links Alexander Fleming to the original discovery of penicillin.",
            "The biography says Fleming was born in 1881 in Lochfield, Ayrshire, Scotland.",
        ],
        source=pdf(
            "1748d86c-4701-5b97-a3cd-f11cad8f9fca",
            "The Penicillin Pioneer: Alexander Fleming’s Journey to a Medical Breakthrough",
            2,
        ),
        entities=(WP + "Rm1BdOKF3DzuOMQMiNjaVwo", MED + "DiscoveryOfPenicillin"),
    ),
    case(
        "graph_to_vector",
        "I keep mixing up the dates for the discovery of X-rays and the early demonstrations in Berlin. "
        "What year were X-rays discovered, and what dates does the Berlin article give for the first public "
        "X-ray and Paul Spies's talk at the Reichstag?",
        [
            "The ontology dates the discovery of X-rays to 1895.",
            "According to the Berlin article, the first publicly taken X-ray in Berlin was on 20 January 1896.",
            "Paul Spies spoke to the Reichstag on 13 February 1896.",
        ],
        source=pdf(
            "a0d04821-3aef-534c-926a-e193e5f99850",
            "Rectification of Erroneous Chronological Dating of Three Anecdotal Events "
            "Occurring in the Early History of Radiology in Berlin",
            1,
        ),
        entities=(MED + "DiscoveryOfXRays", WP + "RmgulkYYFBHiqwrLs2IAudz"),
    ),
    case(
        "graph_to_vector",
        "Whose smallpox vaccination experiment became the model for the campaign in the Ligurian Republic, "
        "when was the experiment, and which medical society helped spread the practice there?",
        [
            "The graph links Edward Jenner to the 1796 smallpox vaccination experiment.",
            "The Ligurian article identifies the Medical Emulation Society (Società Medica di Emulazione).",
        ],
        source=pdf(
            "1b22ddba-92d4-5115-a830-4e534e42db19",
            "The history of smallpox vaccination in Italy: the vaccination campaign in the Ligurian Republic "
            "between the end of the Ancien Régime and the advent of the Napoleonic period (1797-1805)",
            1,
            3,
        ),
        entities=(
            MED + "JennerVaccination1796",
            WP + "RVopWDsmnO8vtcUUvWgJO9Y",
            WP + "Rzym3LdFLmzamWqi0acmgdu",
        ),
    ),
]


def validate_inputs(dataset: DataFrame) -> None:
    if dataset.empty:
        return
    questions = {record["inputs"]["question"] for record in RECORDS}
    if any(row.get("question") not in questions for row in dataset["inputs"]):
        raise ValueError(
            "The MLflow dataset contains a different set of questions. "
            "Use the other GraphRAG dataset name to keep the sets separate."
        )
