// Client for the workspace sender identity (/compliance) and the contact audit export.
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Request from "@/lib/api/client/Request";
import { downloadBlob } from "@/lib/api/client/app/contacts/exportContacts";

export interface ComplianceSettings {
    company_name: string;
    legal_form: string;
    address_line: string;
    postcode: string;
    city: string;
    country: string;
    kvk_number: string;
    vat_number: string;
    language: "nl" | "en";
    data_source_enabled: boolean;
    data_source_text: string;
    privacy_policy_url: string;
    eu_targeting: boolean;
    updated_at?: string | null;
}

export interface ComplianceResponse {
    settings: ComplianceSettings;
    complete: boolean;
    identity_line: string;
    source_line_example: string;
}

export const COMPLIANCE_KEY = ["compliance"] as const;

export const complianceQuery = queryOptions({
    queryKey: COMPLIANCE_KEY,
    queryFn: () => Request<ComplianceResponse>({ method: "GET", url: "/compliance", authorization: true }),
});

export const useCompliance = () => useQuery(complianceQuery);

export function useSaveCompliance() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (body: ComplianceSettings) => Request<ComplianceResponse>({ method: "PUT", url: "/compliance", data: body, authorization: true }),
        onSuccess: (data) => qc.setQueryData(COMPLIANCE_KEY, data),
        onSettled: () => qc.invalidateQueries({ queryKey: COMPLIANCE_KEY }),
    });
}

// Default data-source wording per language; {source} is the site the contact was found on.
export const DEFAULT_SOURCE_TEXT = {
    nl: "U ontvangt deze e-mail omdat uw zakelijke contactgegevens openbaar vermeld staan op {source}.",
    en: "You are receiving this email because your business contact details are listed publicly on {source}.",
} as const;

// Mirrors the server's checks so the form can explain a refusal before saving.
export function identityProblems(s: ComplianceSettings): string[] {
    const out: string[] = [];
    if (!s.company_name.trim()) out.push("Company name");
    if (!s.address_line.trim()) out.push("Street address");
    if (!s.postcode.trim()) out.push("Postcode");
    if (!s.city.trim()) out.push("City");
    if (!s.kvk_number.trim()) out.push("KvK number");
    const nl = !s.country.trim() || s.country.trim().toUpperCase() === "NL";
    if (nl && s.postcode.trim() && !/^[1-9][0-9]{3} ?[A-Za-z]{2}$/.test(s.postcode.trim())) out.push("Postcode (like 1015 BA)");
    if (nl && s.kvk_number.trim() && !/^[0-9]{8}$/.test(s.kvk_number.replace(/\s/g, ""))) out.push("KvK number (8 digits)");
    return out;
}

// Downloads one contact's audit trail as CSV.
export async function downloadContactAudit(contactId: string) {
    const blob = await Request<Blob>({ method: "GET", url: `/contacts/${contactId}/audit.csv`, authorization: true, responseType: "blob" });
    downloadBlob(blob, `audit-${contactId}.csv`);
}
