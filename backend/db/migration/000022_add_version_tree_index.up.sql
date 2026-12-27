CREATE INDEX IF NOT EXISTS idx_gen_docs_version_tree ON generated_documents (product_id, doc_type, shipment_id, version DESC);

