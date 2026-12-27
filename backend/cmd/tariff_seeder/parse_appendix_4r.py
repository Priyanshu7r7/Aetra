#!/usr/bin/env python3
"""
Appendix 4R RoDTEP Tariff Parser
Extracts 10,642 official tariff records from DGFT Notification No. 32 (w.e.f. 10.10.2024).
"""

import subprocess
import os
import re
import json

PDF_PATH = "Appendix+4R+wef+10th+October+2024.pdf"
OUTPUT_JSON = "backend/cmd/tariff_seeder/rodtep_rates_2024.json"

UQC_MAP = {
    "kg": "KGS",
    "mt": "MT",
    "m2": "SQM",
    "m3": "CBM",
    "u": "UNT",
    "l": "LTR",
    "g": "GMS",
    "m": "MTR",
    "pa": "PRS",
    "tu": "THU",
    "c/k": "CRK",
    "gi f/s": "GIF",
}

def extract_text_from_pdf():
    print(f"Extracting layout text from {PDF_PATH} using pdftotext...")
    res = subprocess.run(["pdftotext", "-layout", PDF_PATH, "-"], stdout=subprocess.PIPE, check=True)
    return res.stdout.decode("utf-8", errors="ignore")

def parse_records(text):
    pages = text.split("\x0c")
    entry_pattern = re.compile(r"^\s*(\d+)\s+(\d{8})")
    footer_pattern = re.compile(r"(Page\s+\d+|Note #:)", re.IGNORECASE)

    raw_records = []
    for pno, page in enumerate(pages):
        lines = page.splitlines()
        header_idx = -1
        c1 = c2 = c4 = c5 = c6 = -1
        for i, l in enumerate(lines):
            if "`(" in l and "`(1)" in l:
                header_idx = i
                c1 = l.find("`(1)")
                c2 = l.find("`(2)")
                c4 = l.find("`(4)")
                c5 = l.find("`(5)")
                c6 = l.find("`(6)")
                break
        if header_idx == -1:
            continue

        entry_line_indices = []
        for i in range(header_idx + 1, len(lines)):
            l = lines[i]
            if footer_pattern.search(l):
                break
            if entry_pattern.match(l):
                entry_line_indices.append(i)

        for k, s_idx in enumerate(entry_line_indices):
            e_idx = entry_line_indices[k+1] if k + 1 < len(entry_line_indices) else len(lines)
            entry_lines = []
            for j in range(s_idx, e_idx):
                l = lines[j]
                if footer_pattern.search(l):
                    break
                entry_lines.append(l)

            first_line = entry_lines[0]
            m = entry_pattern.match(first_line)
            entry_num = int(m.group(1))
            hsn = m.group(2)

            desc_parts = []
            uqc_found = ""
            rate_found = ""
            cap_found = ""

            for el_idx, el in enumerate(entry_lines):
                padded = el.ljust(c6 + 25)

                if el_idx == 0:
                    hsn_pos = el.find(hsn)
                    d_start = hsn_pos + len(hsn) if hsn_pos != -1 else c2 + 4
                else:
                    d_start = c2 - 2

                d_part = padded[d_start:c4-3].strip()
                if d_part:
                    desc_parts.append(d_part)

                uqc_rate_slot = padded[c4-3:c6+15]
                
                rs_match = re.search(r"\b(Rs\.?\s*\d+(?:\.\d+)?)\b", uqc_rate_slot)
                pct_match = re.search(r"(\d+(?:\.\d+)?\s*%)", uqc_rate_slot)
                nil_match = re.search(r"\b(NIL)\b", uqc_rate_slot)
                rate_m = rs_match or pct_match or nil_match

                if rate_m:
                    if not rate_found:
                        rate_found = rate_m.group(1).strip()
                    before_rate = uqc_rate_slot[:rate_m.start()].strip()
                    if before_rate and not uqc_found:
                        uqc_found = before_rate
                    after_rate = uqc_rate_slot[rate_m.end():].strip()
                    if after_rate and not cap_found:
                        cap_m = re.search(r"^(\d+(?:\.\d+)?)", after_rate)
                        if cap_m:
                            cap_found = cap_m.group(1)
                else:
                    cand = uqc_rate_slot[:c5-c4].strip()
                    if cand and not uqc_found:
                        uqc_found = cand

            raw_records.append({
                "entry_num": entry_num,
                "hsn": hsn,
                "desc": " ".join(desc_parts),
                "uqc": uqc_found,
                "rate": rate_found,
                "cap": cap_found
            })

    return raw_records

def normalize_records(raw_records):
    normalized = []
    for r in raw_records:
        entry_num = r["entry_num"]
        hsn = r["hsn"].strip()
        desc = r["desc"].strip()
        raw_uqc = r["uqc"].strip()
        raw_rate = r["rate"].strip()
        raw_cap = r["cap"].strip() if r["cap"] else None

        # Normalize UQC
        clean_uqc = UQC_MAP.get(raw_uqc.lower(), raw_uqc.upper())

        # Normalize Rate
        if raw_rate == "NIL":
            rate_type = "NIL"
            rate_value = 0.0
        elif raw_rate.startswith("Rs") or raw_rate.startswith("Rs."):
            rate_type = "FIXED_PER_UQC"
            m_num = re.search(r"(\d+(?:\.\d+)?)", raw_rate)
            rate_value = float(m_num.group(1)) if m_num else 0.0
        elif "%" in raw_rate:
            rate_type = "PERCENT"
            m_num = re.search(r"(\d+(?:\.\d+)?)", raw_rate)
            rate_value = float(m_num.group(1)) if m_num else 0.0
        else:
            raise ValueError(f"Unknown rate format in entry {entry_num}: {raw_rate}")

        cap_val = float(raw_cap) if raw_cap else None

        normalized.append({
            "country_code": "IN",
            "scheme_type": "RODTEP",
            "entry_number": entry_num,
            "hsn_code": hsn,
            "description": desc,
            "rate_type": rate_type,
            "rate_value": rate_value,
            "cap_per_unit": cap_val,
            "uqc": clean_uqc,
            "effective_from": "2024-10-10",
            "notification": "Notification No. 32 Dated 30.09.2024",
            "is_active": True
        })

    return normalized

def audit_records(records):
    assert len(records) == 10642, f"Expected 10642 records, got {len(records)}"
    
    # Assert benchmarks
    benchmarks = {
        "10063090": {"rate_type": "PERCENT", "rate_value": 0.9, "cap_per_unit": None, "uqc": "KGS"},
        "10063020": {"rate_type": "PERCENT", "rate_value": 0.9, "cap_per_unit": None, "uqc": "KGS"},
        "52081110": {"rate_type": "PERCENT", "rate_value": 3.5, "cap_per_unit": 8.5, "uqc": "SQM"},
        "44012100": {"rate_type": "FIXED_PER_UQC", "rate_value": 400.0, "cap_per_unit": None, "uqc": "MT"},
        "21069020": {"rate_type": "NIL", "rate_value": 0.0, "cap_per_unit": None, "uqc": "KGS"},
        "85171300": {"rate_type": "FIXED_PER_UQC", "rate_value": 24.50, "cap_per_unit": None, "uqc": "UNT"},
        "85044030": {"rate_type": "FIXED_PER_UQC", "rate_value": 3.50, "cap_per_unit": None, "uqc": "UNT"},
        "84013000": {"rate_type": "PERCENT", "rate_value": 0.9, "cap_per_unit": None, "uqc": "GIF"},
        "98010030": {"rate_type": "PERCENT", "rate_value": 0.5, "cap_per_unit": None, "uqc": "KGS"},
    }

    by_hsn = {r["hsn_code"]: r for r in records}
    for hsn, expected in benchmarks.items():
        actual = by_hsn.get(hsn)
        assert actual is not None, f"Benchmark HSN {hsn} missing!"
        for field, exp_val in expected.items():
            act_val = actual[field]
            assert act_val == exp_val, f"Benchmark HSN {hsn} mismatch on {field}: expected {exp_val}, got {act_val}"

    print(f"All 9 critical benchmarks passed verification perfectly!")

def main():
    text = extract_text_from_pdf()
    raw = parse_records(text)
    print(f"Extracted {len(raw)} raw records.")
    records = normalize_records(raw)
    print(f"Normalized {len(records)} records.")
    audit_records(records)

    with open(OUTPUT_JSON, "w", encoding="utf-8") as f:
        json.dump(records, f, indent=2, ensure_ascii=False)

    print(f"Successfully saved {len(records)} verified records to {OUTPUT_JSON}!")

if __name__ == "__main__":
    main()
