// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/document"
	"github.com/ostendorf-cloud/cashflut/internal/file"
)

func toContractDocument(d document.Document) gen.ContractDocument {
	return gen.ContractDocument{
		Id: d.ID, Name: d.Name, ContentType: gen.ContractDocumentContentType(d.ContentType), SizeBytes: int(d.SizeBytes),
		CreatedAt: d.CreatedAt,
	}
}

func (a *api) ListContractDocuments(ctx context.Context, r gen.ListContractDocumentsRequestObject) (gen.ListContractDocumentsResponseObject, error) {
	rows, next, err := a.Documents.List(ctx, userFrom(ctx).ID, r.Id, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListContractDocuments200JSONResponse{Items: []gen.ContractDocument{}, NextCursor: next}
	for _, d := range rows {
		out.Items = append(out.Items, toContractDocument(d))
	}
	return out, nil
}

func (a *api) UploadContractDocument(ctx context.Context, r gen.UploadContractDocumentRequestObject) (gen.UploadContractDocumentResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	d, err := a.Documents.Upload(ctx, id, r.Id, func() (string, []byte, error) { return readFile(r.Body) })
	if err != nil {
		return nil, err
	}
	return gen.UploadContractDocument201JSONResponse(toContractDocument(d)), nil
}

// documentResponse answers with the file of a document.
type documentResponse struct{ file.Content }

func (x documentResponse) VisitGetContractDocumentContentResponse(w http.ResponseWriter) error {
	return writeFile(w, x.Content)
}

func (a *api) GetContractDocumentContent(ctx context.Context, r gen.GetContractDocumentContentRequestObject) (gen.GetContractDocumentContentResponseObject, error) {
	content, err := a.Documents.Content(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return documentResponse{content}, nil
}

func (a *api) DeleteContractDocument(ctx context.Context, r gen.DeleteContractDocumentRequestObject) (gen.DeleteContractDocumentResponseObject, error) {
	if err := a.Documents.Remove(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteContractDocument204Response{}, nil
}

func (a *api) CountContractDocuments(ctx context.Context, r gen.CountContractDocumentsRequestObject) (gen.CountContractDocumentsResponseObject, error) {
	n, err := a.Documents.Count(ctx, userFrom(ctx).ID, document.Scope{ContractID: r.Params.ContractId, AccountID: r.Params.AccountId})
	if err != nil {
		return nil, err
	}
	return gen.CountContractDocuments200JSONResponse{Documents: int(n.Documents), DocumentSet: &n.DocumentSet}, nil
}
