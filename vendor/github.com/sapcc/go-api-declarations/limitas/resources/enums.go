// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import "github.com/sapcc/go-api-declarations/liquid"

// CommitmentStatus is an enum containing the various lifecycle states of type [Commitment].
// There are six possible values:
//
//   - [CommitmentStatusPlanned] ("planned") means that the commitment has a ConfirmBy date in the future.
//     Planned commitments are used to notify the cloud about future resource demand.
//     The cloud has not committed to fulfilling this resource demand in the future.
//   - [CommitmentStatusPending] ("pending") means that the commitment has a ConfirmBy date in the past, but the cloud has not confirmed it yet.
//     Commitments may be in this state when there is not enough capacity to cover all current resource demands, or if the commitment is subject to approval by cloud operators.
//   - [CommitmentStatusConfirmed] ("confirmed") means that the commitment has been confirmed and is being honored by the cloud.
//     Confirmed commitments represent current resource demand that the cloud is able and willing to guarantee.
//   - [CommitmentStatusSuperseded] ("superseded") means that the commitment is no longer being honored by the cloud because it has been replaced by other commitments.
//     For example, when splitting a commitment into two halves, the new commitments will have the same status as the old commitment, and the old commitment will move into this status.
//   - [CommitmentStatusExpired] ("expired") means that the commitment is no longer being honored by the cloud because its lifetime has expired.
//     Expired commitments can be renewed by the user manually, but that involves creating a new commitment separately, such that ConfirmBy of the new commitment is equal to ExpiresAt of the old commitment.
//   - [CommitmentStatusDeleted] ("deleted") means that the commitment was deleted, but has not been garbage-collected from the Limes database yet.
//
// Commitments in [CommitmentStatusSuperseded], [CommitmentStatusExpired] or [CommitmentStatusDeleted] are obsolete, that is: They will not appear in commitment lists by default, and querying for them requires elevated permissions.
//
// Commitments may be created in [CommitmentStatusPlanned] (for confirmation at a later date), [CommitmentStatusPending] (for confirmation as soon as capacity is available) or [CommitmentStatusConfirmed] (if capacity is available for immediate confirmation). Once created, the following state transitions are allowed:
//
//   - from [CommitmentStatusPlanned] to [CommitmentStatusPending] (once the ConfirmBy date has passed)
//   - from [CommitmentStatusPending] to [CommitmentStatusConfirmed] (once capacity has become available to confirm the commitment)
//   - from any non-obsolete status to [CommitmentStatusExpired] (once the ExpiresAt date has passed)
//   - from any non-obsolete status to [CommitmentStatusSuperseded] (if operations such as splitting or merging replace the commitment with another commitment or multiple other commitments)
//   - from any non-obsolete status to [CommitmentStatusDeleted] (if the commitment is deleted by a user)
type CommitmentStatus = liquid.CommitmentStatus

const (
	CommitmentStatusPlanned    CommitmentStatus = liquid.CommitmentStatusPlanned
	CommitmentStatusPending    CommitmentStatus = liquid.CommitmentStatusPending
	CommitmentStatusConfirmed  CommitmentStatus = liquid.CommitmentStatusConfirmed
	CommitmentStatusSuperseded CommitmentStatus = liquid.CommitmentStatusSuperseded
	CommitmentStatusExpired    CommitmentStatus = liquid.CommitmentStatusExpired
	CommitmentStatusDeleted    CommitmentStatus = "deleted" // TODO: once #117 is approved and merged, merge it into this feature branch and make this into an alias of liquid.CommitmentStatusDeleted
)

// CommitmentTransferStatus is an enum containing the possible values of [Commitment.TransferStatus].
// There are three possible values:
//   - [CommitmentTransferStatusNone] ("", default status) means that the commitment is not ready for transfer.
//   - [CommitmentTransferStatusPublic] ("public") means that the commitment is ready for transfer, and can be seen by any other user who might want to take it over.
//   - [CommitmentTransferStatusUnlisted] ("unlisted") means that the commitment is ready for transfer, but can only be taken over by other users who know the commitment's transfer token.
type CommitmentTransferStatus string

const (
	CommitmentTransferStatusNone     CommitmentTransferStatus = ""
	CommitmentTransferStatusPublic   CommitmentTransferStatus = "public"
	CommitmentTransferStatusUnlisted CommitmentTransferStatus = "unlisted"
)
