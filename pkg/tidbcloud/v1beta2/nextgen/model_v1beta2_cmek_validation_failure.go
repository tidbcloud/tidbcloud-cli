/*
TiDB Cloud Premium API

*TiDB Cloud API is in beta.*  This API manages [TiDB Cloud Premium](https://docs.pingcap.com/tidbcloud/select-cluster-tier/#tidb-cloud-premium) instances. For more information about TiDB Cloud API, see [TiDB Cloud API Overview](https://docs.pingcap.com/api/tidb-cloud-api-overview/).  The public connection setting endpoints also support TiDB Cloud Essential V2 instances.  # Overview  The TiDB Cloud Premium API (v1beta2) provides [REST](https://en.wikipedia.org/wiki/REST) endpoints to manage TiDB Cloud Premium instances and related resources.  You can use this API to manage the following resources:  - **TiDB Cloud Premium instance**: manage the lifecycle and configuration of TiDB Cloud Premium instances, including passwords, CA certificates, and cloud provider information. - **Public connection setting**: enable or disable public connections and manage IP access lists for Premium and Essential V2 instances. - **Customer-managed encryption key**: retrieve the IAM principal and verify KMS access before creating a Premium instance on AWS or Alibaba Cloud. - **Backup**: manage backups for TiDB Cloud Premium instances, including backup-based restore. - **Region**: retrieve available regions for deploying TiDB Cloud Premium instances.  # Get Started  This guide helps you make your first API call to the TiDB Cloud Premium API. You will learn how to authenticate a request, build a request, and interpret the response.  1. Create a [TiDB Cloud account](https://tidbcloud.com/signup) if you do not already have one. 2. In the [TiDB Cloud console](https://tidbcloud.com/), go to **Organization** > **API Keys** and create an API key. For more information, see [API key management](#section/Authentication/API-key-management). 3. Make your first API call.   To get all TiDB Cloud Premium instances in your organization, run the following command in your terminal. Replace `YOUR_PUBLIC_KEY` and `YOUR_PRIVATE_KEY` with your own key values.   ```bash  curl --digest \\    --user 'YOUR_PUBLIC_KEY:YOUR_PRIVATE_KEY' \\    --request GET \\    --url 'https://cloud.tidbapi.com/v1beta2/tidbs' \\    --header 'Accept: application/json'  ```  4. The API returns a JSON list of your TiDB Cloud Premium instances. If none exist, the response contains an empty list.  # Authentication  The TiDB Cloud API supports [HTTP Digest Authentication](https://en.wikipedia.org/wiki/Digest_access_authentication) with API keys and OAuth Bearer tokens. OAuth clients send the token in the `Authorization: Bearer <token>` header. It protects your private key from being sent over the network. For more details about HTTP Digest Authentication, refer to the [IETF RFC](https://datatracker.ietf.org/doc/html/rfc7616).  ## API key overview  - The API key contains a public key and a private key, which act as the username and password required in the HTTP Digest Authentication. The private key only displays upon the key creation. - The API key belongs to your organization and acts as the `Organization Owner` role. You can check [permissions of owner](https://docs.pingcap.com/tidbcloud/manage-user-access#configure-member-roles). - You must provide the correct API key in every request. Otherwise, TiDB Cloud responds with a `401` error.  ## API key management  ### Create an API key  Only the **owner** of an organization can create an API key.  To create an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **Create API Key**. 4. Enter a description for your API key. 5. Configure the role and scope for the API key. For more information about the permissions of a role, see [User roles](https://docs.pingcap.com/tidbcloud/manage-user-access/#user-roles). 6. Click **Generate API Key**. Copy and save the public key and the private key. 7. Make sure that you have copied and saved the private key in a secure location. The private key only displays upon the creation. After leaving this page, you will not be able to get the full private key again. 8. Click **Done**.  ### View details of an API key  To view details of an API key, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. You can view the details of the API keys on the page.  ### Edit an API key  Only the **owner** of an organization can modify an API key.  To edit an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to change, and then click **Update Role**. 4. You can update the description and role of the API key. 5. Click **Update**.  ### Delete an API key  Only the **owner** of an organization can delete an API key.  To delete an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to delete, and then click **Delete**. 4. Click **I understand, delete it.**  # API Changelog  This changelog lists all changes to the TiDB Cloud Premium API (v1beta2).  <!-- In reverse chronological order -->  ## 20260924  - Published CMEK IAM principal retrieval and verification APIs for Premium instances on AWS and Alibaba Cloud.  ## 20260923  - Added APIs to get and update public connection settings for Premium and Essential V2 instances.  ## 20260428  - Initial release of the TiDB Cloud Premium API (v1beta2), including the following resources and endpoints:  * TiDB Cloud Premium instance   * [List TiDB Cloud Premium instances](#tag/TiDB-Instance/operation/TidbService_ListTidbs)   * [Create a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_CreateTidb)   * [Get a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetTidb)   * [Delete a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_DeleteTidb)   * [Update a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_UpdateTidb)   * [Reset the root password of a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_ResetRootPassword)   * [Get cloud provider information for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCloudProviderInfo)   * [Get the CA certificate download URL for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCaCertificateDownloadUrl)  * Backup   * [List backups for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_ListTidbBackups)   * [Delete a backup for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_DeleteTidbBackup)   * [Restore a TiDB Cloud Premium instance from a backup](#tag/Backup/operation/TidbService_RestoreTidb)   * [Get restore status for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_GetRestoreStatus)  * Region   * [List regions](#tag/Region/operation/RegionService_ListRegions)

API version: v1beta2
*/

// Code generated by OpenAPI Generator (https://openapi-generator.tech); DO NOT EDIT.

package nextgen

import (
	"encoding/json"
)

// checks if the V1beta2CmekValidationFailure type satisfies the MappedNullable interface at compile time
var _ MappedNullable = &V1beta2CmekValidationFailure{}

// V1beta2CmekValidationFailure struct for V1beta2CmekValidationFailure
type V1beta2CmekValidationFailure struct {
	// The failure category.
	Reason *CmekValidationFailureReason `json:"reason,omitempty"`
	// The step that failed.
	Stage *CmekValidationFailureStage `json:"stage,omitempty"`
	// Whether validating again can succeed without a change on your side.
	Retryable *bool `json:"retryable,omitempty"`
	// What to correct before validating again.
	Guidance *string `json:"guidance,omitempty"`
	// The cloud provider's request ID, when it returned one.
	ProviderRequestId    *string `json:"providerRequestId,omitempty"`
	AdditionalProperties map[string]interface{}
}

type _V1beta2CmekValidationFailure V1beta2CmekValidationFailure

// NewV1beta2CmekValidationFailure instantiates a new V1beta2CmekValidationFailure object
// This constructor will assign default values to properties that have it defined,
// and makes sure properties required by API are set, but the set of arguments
// will change when the set of required properties is changed
func NewV1beta2CmekValidationFailure() *V1beta2CmekValidationFailure {
	this := V1beta2CmekValidationFailure{}
	return &this
}

// NewV1beta2CmekValidationFailureWithDefaults instantiates a new V1beta2CmekValidationFailure object
// This constructor will only assign default values to properties that have it defined,
// but it doesn't guarantee that properties required by API are set
func NewV1beta2CmekValidationFailureWithDefaults() *V1beta2CmekValidationFailure {
	this := V1beta2CmekValidationFailure{}
	return &this
}

// GetReason returns the Reason field value if set, zero value otherwise.
func (o *V1beta2CmekValidationFailure) GetReason() CmekValidationFailureReason {
	if o == nil || IsNil(o.Reason) {
		var ret CmekValidationFailureReason
		return ret
	}
	return *o.Reason
}

// GetReasonOk returns a tuple with the Reason field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidationFailure) GetReasonOk() (*CmekValidationFailureReason, bool) {
	if o == nil || IsNil(o.Reason) {
		return nil, false
	}
	return o.Reason, true
}

// HasReason returns a boolean if a field has been set.
func (o *V1beta2CmekValidationFailure) HasReason() bool {
	if o != nil && !IsNil(o.Reason) {
		return true
	}

	return false
}

// SetReason gets a reference to the given CmekValidationFailureReason and assigns it to the Reason field.
func (o *V1beta2CmekValidationFailure) SetReason(v CmekValidationFailureReason) {
	o.Reason = &v
}

// GetStage returns the Stage field value if set, zero value otherwise.
func (o *V1beta2CmekValidationFailure) GetStage() CmekValidationFailureStage {
	if o == nil || IsNil(o.Stage) {
		var ret CmekValidationFailureStage
		return ret
	}
	return *o.Stage
}

// GetStageOk returns a tuple with the Stage field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidationFailure) GetStageOk() (*CmekValidationFailureStage, bool) {
	if o == nil || IsNil(o.Stage) {
		return nil, false
	}
	return o.Stage, true
}

// HasStage returns a boolean if a field has been set.
func (o *V1beta2CmekValidationFailure) HasStage() bool {
	if o != nil && !IsNil(o.Stage) {
		return true
	}

	return false
}

// SetStage gets a reference to the given CmekValidationFailureStage and assigns it to the Stage field.
func (o *V1beta2CmekValidationFailure) SetStage(v CmekValidationFailureStage) {
	o.Stage = &v
}

// GetRetryable returns the Retryable field value if set, zero value otherwise.
func (o *V1beta2CmekValidationFailure) GetRetryable() bool {
	if o == nil || IsNil(o.Retryable) {
		var ret bool
		return ret
	}
	return *o.Retryable
}

// GetRetryableOk returns a tuple with the Retryable field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidationFailure) GetRetryableOk() (*bool, bool) {
	if o == nil || IsNil(o.Retryable) {
		return nil, false
	}
	return o.Retryable, true
}

// HasRetryable returns a boolean if a field has been set.
func (o *V1beta2CmekValidationFailure) HasRetryable() bool {
	if o != nil && !IsNil(o.Retryable) {
		return true
	}

	return false
}

// SetRetryable gets a reference to the given bool and assigns it to the Retryable field.
func (o *V1beta2CmekValidationFailure) SetRetryable(v bool) {
	o.Retryable = &v
}

// GetGuidance returns the Guidance field value if set, zero value otherwise.
func (o *V1beta2CmekValidationFailure) GetGuidance() string {
	if o == nil || IsNil(o.Guidance) {
		var ret string
		return ret
	}
	return *o.Guidance
}

// GetGuidanceOk returns a tuple with the Guidance field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidationFailure) GetGuidanceOk() (*string, bool) {
	if o == nil || IsNil(o.Guidance) {
		return nil, false
	}
	return o.Guidance, true
}

// HasGuidance returns a boolean if a field has been set.
func (o *V1beta2CmekValidationFailure) HasGuidance() bool {
	if o != nil && !IsNil(o.Guidance) {
		return true
	}

	return false
}

// SetGuidance gets a reference to the given string and assigns it to the Guidance field.
func (o *V1beta2CmekValidationFailure) SetGuidance(v string) {
	o.Guidance = &v
}

// GetProviderRequestId returns the ProviderRequestId field value if set, zero value otherwise.
func (o *V1beta2CmekValidationFailure) GetProviderRequestId() string {
	if o == nil || IsNil(o.ProviderRequestId) {
		var ret string
		return ret
	}
	return *o.ProviderRequestId
}

// GetProviderRequestIdOk returns a tuple with the ProviderRequestId field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidationFailure) GetProviderRequestIdOk() (*string, bool) {
	if o == nil || IsNil(o.ProviderRequestId) {
		return nil, false
	}
	return o.ProviderRequestId, true
}

// HasProviderRequestId returns a boolean if a field has been set.
func (o *V1beta2CmekValidationFailure) HasProviderRequestId() bool {
	if o != nil && !IsNil(o.ProviderRequestId) {
		return true
	}

	return false
}

// SetProviderRequestId gets a reference to the given string and assigns it to the ProviderRequestId field.
func (o *V1beta2CmekValidationFailure) SetProviderRequestId(v string) {
	o.ProviderRequestId = &v
}

func (o V1beta2CmekValidationFailure) MarshalJSON() ([]byte, error) {
	toSerialize, err := o.ToMap()
	if err != nil {
		return []byte{}, err
	}
	return json.Marshal(toSerialize)
}

func (o V1beta2CmekValidationFailure) ToMap() (map[string]interface{}, error) {
	toSerialize := map[string]interface{}{}
	if !IsNil(o.Reason) {
		toSerialize["reason"] = o.Reason
	}
	if !IsNil(o.Stage) {
		toSerialize["stage"] = o.Stage
	}
	if !IsNil(o.Retryable) {
		toSerialize["retryable"] = o.Retryable
	}
	if !IsNil(o.Guidance) {
		toSerialize["guidance"] = o.Guidance
	}
	if !IsNil(o.ProviderRequestId) {
		toSerialize["providerRequestId"] = o.ProviderRequestId
	}

	for key, value := range o.AdditionalProperties {
		toSerialize[key] = value
	}

	return toSerialize, nil
}

func (o *V1beta2CmekValidationFailure) UnmarshalJSON(data []byte) (err error) {
	varV1beta2CmekValidationFailure := _V1beta2CmekValidationFailure{}

	err = json.Unmarshal(data, &varV1beta2CmekValidationFailure)

	if err != nil {
		return err
	}

	*o = V1beta2CmekValidationFailure(varV1beta2CmekValidationFailure)

	additionalProperties := make(map[string]interface{})

	if err = json.Unmarshal(data, &additionalProperties); err == nil {
		delete(additionalProperties, "reason")
		delete(additionalProperties, "stage")
		delete(additionalProperties, "retryable")
		delete(additionalProperties, "guidance")
		delete(additionalProperties, "providerRequestId")
		o.AdditionalProperties = additionalProperties
	}

	return err
}

type NullableV1beta2CmekValidationFailure struct {
	value *V1beta2CmekValidationFailure
	isSet bool
}

func (v NullableV1beta2CmekValidationFailure) Get() *V1beta2CmekValidationFailure {
	return v.value
}

func (v *NullableV1beta2CmekValidationFailure) Set(val *V1beta2CmekValidationFailure) {
	v.value = val
	v.isSet = true
}

func (v NullableV1beta2CmekValidationFailure) IsSet() bool {
	return v.isSet
}

func (v *NullableV1beta2CmekValidationFailure) Unset() {
	v.value = nil
	v.isSet = false
}

func NewNullableV1beta2CmekValidationFailure(val *V1beta2CmekValidationFailure) *NullableV1beta2CmekValidationFailure {
	return &NullableV1beta2CmekValidationFailure{value: val, isSet: true}
}

func (v NullableV1beta2CmekValidationFailure) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.value)
}

func (v *NullableV1beta2CmekValidationFailure) UnmarshalJSON(src []byte) error {
	v.isSet = true
	return json.Unmarshal(src, &v.value)
}
