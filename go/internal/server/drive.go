package server

import (
	"context"
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
)

func init() {
	handle(protocol.MethodDriveList, func(s *Server, ctx context.Context, p protocol.DriveListParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		l, err := i.DriveList(ctx, p)
		return l, driveError(err)
	})
	handle(protocol.MethodDriveMeasure, func(s *Server, ctx context.Context, p protocol.DriveMeasureParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		m, err := i.DriveMeasure(ctx, p)
		return m, driveError(err)
	})
	handle(protocol.MethodDriveDownload, func(s *Server, _ context.Context, p protocol.DriveDownloadParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		id, err := i.DriveDownload(p)
		return protocol.DriveDownloadID{ID: p.ID, Download: id}, driveError(err)
	})
	handle(protocol.MethodDriveCancel, func(s *Server, _ context.Context, p protocol.DriveDownloadID) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		i.CancelDownload(p.Download)
		return empty{}, nil
	})
	handle(protocol.MethodDriveDownloadAll, func(s *Server, _ context.Context, p protocol.DriveDownloadAllParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil && len(p.Items) == 0 {
			err = bad("%s: nothing to download", protocol.MethodDriveDownloadAll)
		}
		if err != nil {
			return nil, err
		}
		r, err := i.DriveDownloadAll(p)
		return r, driveError(err)
	})
	handle(protocol.MethodDriveSettings, func(s *Server, _ context.Context, p protocol.DriveSettingsParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil && p.Folder == nil && p.AtOnce == 0 {
			err = bad("%s: nothing to change", protocol.MethodDriveSettings)
		}
		if err != nil {
			return nil, err
		}
		return empty{}, driveError(i.SetDownloads(p))
	})
	handle(protocol.MethodDriveMkdir, func(s *Server, ctx context.Context, p protocol.DriveMkdirParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		c, err := i.DriveMkdir(ctx, p)
		return c, driveError(err)
	})
	handle(protocol.MethodDriveRename, func(s *Server, ctx context.Context, p protocol.DriveRenameParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		c, err := i.DriveRename(ctx, p)
		return c, driveError(err)
	})
	handle(protocol.MethodDriveDelete, func(s *Server, ctx context.Context, p protocol.DriveDeleteParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		r, err := i.DriveDelete(ctx, p)
		return r, driveError(err)
	})
	handle(protocol.MethodDriveRead, func(s *Server, ctx context.Context, p protocol.DriveReadParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		r, err := i.DriveRead(ctx, p)
		return r, driveError(err)
	})
	handle(protocol.MethodDriveUpload, func(s *Server, _ context.Context, p protocol.DriveUploadParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		r, err := i.DriveUpload(p)
		return r, driveError(err)
	})
	handle(protocol.MethodDriveCancelUpload, func(s *Server, _ context.Context, p protocol.DriveUploadID) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		i.CancelUpload(p.Upload)
		return empty{}, nil
	})
}

func driveError(err error) error {
	switch {
	case errors.Is(err, taildrive.ErrPath), errors.Is(err, taildrive.ErrLimit), errors.Is(err, taildrop.ErrSetting):
		return bad("%v", err)
	case errors.Is(err, taildrop.ErrFolder):
		return &protocol.Error{Code: protocol.CodeDriveSave, Message: err.Error()}
	}
	return taildropError(err)
}
