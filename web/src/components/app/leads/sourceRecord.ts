import type { Lead } from "@/lib/api/models/app/leads/Lead";

// The public page of the record a lead came from, so anyone can check it is real.
export function sourceRecordURL(lead: Pick<Lead, "provider" | "external_id" | "website" | "maps_url">): string | null {
    const id = lead.external_id?.trim();
    if (!id) return null;
    switch (lead.provider) {
        case "osm":
            return /^(node|way|relation)\/\d+$/.test(id) ? `https://www.openstreetmap.org/${id}` : null;
        case "wikidata":
            return /^Q\d+$/.test(id) ? `https://www.wikidata.org/wiki/${id}` : null;
        case "npi":
            return /^\d{10}$/.test(id) ? `https://npiregistry.cms.hhs.gov/provider-view/${id}` : null;
        case "gleif":
            return /^[A-Z0-9]{20}$/.test(id) ? `https://search.gleif.org/#/record/${id}` : null;
        case "foursquare":
            return `https://foursquare.com/v/${encodeURIComponent(id)}`;
        case "google_places":
        case "gmaps_sidecar":
        case "outscraper":
            return lead.maps_url || null;
        case "searxng":
            return lead.website || null;
        case "directory": {
            const [register, number] = id.split(":");
            if (!number) return null;
            if (register === "brreg") return `https://virksomhet.brreg.no/oppslag/enheter/${encodeURIComponent(number)}`;
            if (register === "companies_house") return `https://find-and-update.company-information.service.gov.uk/company/${encodeURIComponent(number)}`;
            if (register === "sirene") return `https://annuaire-entreprises.data.gouv.fr/entreprise/${encodeURIComponent(number)}`;
            return null;
        }
        default:
            return null;
    }
}
