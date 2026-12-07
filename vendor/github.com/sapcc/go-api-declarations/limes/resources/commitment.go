// SPDX-FileCopyrightText: 2023 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limesresources

import (
	"github.com/sapcc/go-api-declarations/limes"
	resourcesv2 "github.com/sapcc/go-api-declarations/limitas/resources"
	"github.com/sapcc/go-api-declarations/liquid"
)

// Commitment is the API representation of an *existing* commitment as reported by Limes.
type Commitment struct {
	ID               int64                  `json:"id"`
	UUID             string                 `json:"uuid"`
	ServiceType      limes.ServiceType      `json:"service_type"`
	ResourceName     ResourceName           `json:"resource_name"`
	AvailabilityZone limes.AvailabilityZone `json:"availability_zone"`
	Amount           uint64                 `json:"amount"`
	Unit             limes.Unit             `json:"unit,omitzero"`
	Duration         CommitmentDuration     `json:"duration"`
	CreatedAt        limes.UnixEncodedTime  `json:"created_at"`
	// CreatorUUID and CreatorName identify the user who created this commitment.
	// CreatorName is in the format `fmt.Sprintf("%s@%s", userName, userDomainName)`
	// and intended for informational displays only. API access should always use the UUID.
	CreatorUUID string `json:"creator_uuid,omitempty"`
	CreatorName string `json:"creator_name,omitempty"`
	// CanBeDeleted will be true if the commitment can be deleted by the same user
	// who saw this object in response to a GET query.
	CanBeDeleted bool `json:"can_be_deleted,omitempty"`
	// ConfirmBy is only filled if it was set in the CommitmentRequest.
	ConfirmBy *limes.UnixEncodedTime `json:"confirm_by,omitempty"`
	// ConfirmedAt is only filled after the commitment was confirmed.
	ConfirmedAt *limes.UnixEncodedTime `json:"confirmed_at,omitempty"`
	ExpiresAt   limes.UnixEncodedTime  `json:"expires_at"`
	// TransferStatus, TransferToken and TransferStartedAt are only filled while the commitment is marked for transfer.
	TransferStatus    CommitmentTransferStatus `json:"transfer_status,omitempty"`
	TransferToken     *string                  `json:"transfer_token,omitempty"`
	TransferStartedAt *limes.UnixEncodedTime   `json:"transfer_started_at,omitempty"`
	// The state can be derived from other fields, but is included for convenience.
	// This way, API consumers won't need to follow up which combination of fields
	// indicates which state and can use it directly for filtering, sorting, etc.
	Status liquid.CommitmentStatus `json:"status,omitempty"`
	// NotifyOnConfirm can only be set if ConfirmBy is filled.
	// Used to send a mail notification at commitment confirmation.
	NotifyOnConfirm bool `json:"notify_on_confirm,omitempty"`
	// WasRenewed indicates whether this commitment has been renewed.
	// This means that a new commitment was created that will be confirmed when this commitment is set to expire.
	WasRenewed bool `json:"was_renewed,omitempty"`
}

// CommitmentRequest is the API representation of a *new* commitment as requested by a user.
type CommitmentRequest struct {
	ServiceType      limes.ServiceType      `json:"service_type"`
	ResourceName     ResourceName           `json:"resource_name"`
	AvailabilityZone limes.AvailabilityZone `json:"availability_zone"`
	Amount           uint64                 `json:"amount"`
	Duration         CommitmentDuration     `json:"duration"`
	ConfirmBy        *limes.UnixEncodedTime `json:"confirm_by,omitempty"`
	NotifyOnConfirm  bool                   `json:"notify_on_confirm,omitempty"`
}

// CommitmentConversionRule is the API representation of how commitments can be converted into a different resource.
//
// The conversion rate is represented as an integer fraction:
// For example, "FromAmount = 2" of the source resource and "ToAmount = 3" of the target resource corresponds to a 2:3 conversion rate.
type CommitmentConversionRule struct {
	FromAmount     uint64            `json:"from"`
	ToAmount       uint64            `json:"to"`
	TargetService  limes.ServiceType `json:"target_service"`
	TargetResource ResourceName      `json:"target_resource"`
}

// CommitmentTransferStatus is an enum.
type CommitmentTransferStatus = resourcesv2.CommitmentTransferStatus

const (
	// CommitmentTransferStatusNone is the default transfer status,
	// meaning that the commitment is not marked for transfer.
	CommitmentTransferStatusNone = resourcesv2.CommitmentTransferStatusNone

	// CommitmentTransferStatusPublic means that the commitment is marked for transfer,
	// and is visible as such to all other projects.
	CommitmentTransferStatusPublic = resourcesv2.CommitmentTransferStatusPublic

	// CommitmentTransferStatusUnlisted means that the commitment is marked for transfer,
	// but the receiver needs to know the commitment's transfer token.
	CommitmentTransferStatusUnlisted = resourcesv2.CommitmentTransferStatusUnlisted
)

// CommitmentDuration is the parsed representation of a commitment duration.
//
// The behavior of this type is similar to time.Duration or limesrates.Window for short durations
// (which are commonly used in automated tests for convenience and clarity),
// but also allows large durations with calendar-compatible calculations
// (e.g. "1y" is actually one year and not just 365 days).
type CommitmentDuration = resourcesv2.CommitmentDuration

// ParseCommitmentDuration parses the string representation of a CommitmentDuration.
// Acceptable inputs include "5 hours" and "1year,2 \t months,  3days".
func ParseCommitmentDuration(input string) (CommitmentDuration, error) {
	return resourcesv2.ParseCommitmentDuration(input)
}
