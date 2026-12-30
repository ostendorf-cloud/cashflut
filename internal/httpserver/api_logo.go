// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/file"
)

// logoResponse answers with the logo of a bank.
type logoResponse struct{ file.Content }

func (x logoResponse) VisitGetBankLogoContentResponse(w http.ResponseWriter) error {
	return writeFile(w, x.Content)
}

func (a *api) GetBankLogoContent(ctx context.Context, r gen.GetBankLogoContentRequestObject) (gen.GetBankLogoContentResponseObject, error) {
	content, err := a.Logos.Content(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	return logoResponse{content}, nil
}

func (a *api) UploadAccountPicture(ctx context.Context, r gen.UploadAccountPictureRequestObject) (gen.UploadAccountPictureResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	if err := a.Logos.Upload(ctx, id, r.Id, func() ([]byte, error) {
		_, content, err := readFile(r.Body)
		return content, err
	}); err != nil {
		return nil, err
	}
	x, err := a.Accounts.Get(ctx, id, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.UploadAccountPicture200JSONResponse(toAccount(x)), nil
}

func (a *api) DeleteAccountPicture(ctx context.Context, r gen.DeleteAccountPictureRequestObject) (gen.DeleteAccountPictureResponseObject, error) {
	if err := a.Logos.RemovePicture(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteAccountPicture204Response{}, nil
}

// pictureResponse answers with the picture of an account.
type pictureResponse struct{ file.Content }

func (x pictureResponse) VisitGetAccountPictureContentResponse(w http.ResponseWriter) error {
	return writeFile(w, x.Content)
}

func (a *api) GetAccountPictureContent(ctx context.Context, r gen.GetAccountPictureContentRequestObject) (gen.GetAccountPictureContentResponseObject, error) {
	content, err := a.Logos.Picture(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return pictureResponse{content}, nil
}

func (a *api) UploadHouseholdPersonPicture(ctx context.Context, r gen.UploadHouseholdPersonPictureRequestObject) (gen.UploadHouseholdPersonPictureResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	if err := a.Logos.UploadPerson(ctx, id, r.Id, func() ([]byte, error) {
		_, content, err := readFile(r.Body)
		return content, err
	}); err != nil {
		return nil, err
	}
	return gen.UploadHouseholdPersonPicture204Response{}, nil
}

func (a *api) DeleteHouseholdPersonPicture(ctx context.Context, r gen.DeleteHouseholdPersonPictureRequestObject) (gen.DeleteHouseholdPersonPictureResponseObject, error) {
	if err := a.Logos.RemovePersonPicture(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteHouseholdPersonPicture204Response{}, nil
}

func (x pictureResponse) VisitGetHouseholdPersonPictureContentResponse(w http.ResponseWriter) error {
	return writeFile(w, x.Content)
}

func (a *api) GetHouseholdPersonPictureContent(ctx context.Context, r gen.GetHouseholdPersonPictureContentRequestObject) (gen.GetHouseholdPersonPictureContentResponseObject, error) {
	content, err := a.Logos.PersonPicture(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return pictureResponse{content}, nil
}
