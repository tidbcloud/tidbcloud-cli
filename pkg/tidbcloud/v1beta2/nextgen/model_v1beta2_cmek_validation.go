/*
TiDB Cloud Premium API

*TiDB Cloud API is in beta.*  This API manages [TiDB Cloud Premium](https://docs.pingcap.com/tidbcloud/select-cluster-tier/#tidb-cloud-premium) instances. For more information about TiDB Cloud API, see [TiDB Cloud API Overview](https://docs.pingcap.com/api/tidb-cloud-api-overview/).  The public connection setting endpoints also support TiDB Cloud Essential V2 instances.  # Overview  The TiDB Cloud Premium API (v1beta2) provides [REST](https://en.wikipedia.org/wiki/REST) endpoints to manage TiDB Cloud Premium instances and related resources.  You can use this API to manage the following resources:  - **TiDB Cloud Premium instance**: manage the lifecycle and configuration of TiDB Cloud Premium instances, including passwords, CA certificates, and cloud provider information. - **Public connection setting**: enable or disable public connections and manage IP access lists for Premium and Essential V2 instances. - **Customer-managed encryption key**: retrieve the IAM principal and verify KMS access before creating a Premium instance on AWS or Alibaba Cloud. - **Backup**: manage backups for TiDB Cloud Premium instances, including backup-based restore. - **Region**: retrieve available regions for deploying TiDB Cloud Premium instances.  # Get Started  This guide helps you make your first API call to the TiDB Cloud Premium API. You will learn how to authenticate a request, build a request, and interpret the response.  1. Create a [TiDB Cloud account](https://tidbcloud.com/signup) if you do not already have one. 2. In the [TiDB Cloud console](https://tidbcloud.com/), go to **Organization** > **API Keys** and create an API key. For more information, see [API key management](#section/Authentication/API-key-management). 3. Make your first API call.   To get all TiDB Cloud Premium instances in your organization, run the following command in your terminal. Replace `YOUR_PUBLIC_KEY` and `YOUR_PRIVATE_KEY` with your own key values.   ```bash  curl --digest \\    --user 'YOUR_PUBLIC_KEY:YOUR_PRIVATE_KEY' \\    --request GET \\    --url 'https://cloud.tidbapi.com/v1beta2/tidbs' \\    --header 'Accept: application/json'  ```  4. The API returns a JSON list of your TiDB Cloud Premium instances. If none exist, the response contains an empty list.  # Authentication  The TiDB Cloud API supports [HTTP Digest Authentication](https://en.wikipedia.org/wiki/Digest_access_authentication) with API keys and OAuth Bearer tokens. OAuth clients send the token in the `Authorization: Bearer <token>` header. It protects your private key from being sent over the network. For more details about HTTP Digest Authentication, refer to the [IETF RFC](https://datatracker.ietf.org/doc/html/rfc7616).  ## API key overview  - The API key contains a public key and a private key, which act as the username and password required in the HTTP Digest Authentication. The private key only displays upon the key creation. - The API key belongs to your organization and acts as the `Organization Owner` role. You can check [permissions of owner](https://docs.pingcap.com/tidbcloud/manage-user-access#configure-member-roles). - You must provide the correct API key in every request. Otherwise, TiDB Cloud responds with a `401` error.  ## API key management  ### Create an API key  Only the **owner** of an organization can create an API key.  To create an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **Create API Key**. 4. Enter a description for your API key. 5. Configure the role and scope for the API key. For more information about the permissions of a role, see [User roles](https://docs.pingcap.com/tidbcloud/manage-user-access/#user-roles). 6. Click **Generate API Key**. Copy and save the public key and the private key. 7. Make sure that you have copied and saved the private key in a secure location. The private key only displays upon the creation. After leaving this page, you will not be able to get the full private key again. 8. Click **Done**.  ### View details of an API key  To view details of an API key, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. You can view the details of the API keys on the page.  ### Edit an API key  Only the **owner** of an organization can modify an API key.  To edit an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to change, and then click **Update Role**. 4. You can update the description and role of the API key. 5. Click **Update**.  ### Delete an API key  Only the **owner** of an organization can delete an API key.  To delete an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to delete, and then click **Delete**. 4. Click **I understand, delete it.**  # API Changelog  This changelog lists all changes to the TiDB Cloud Premium API (v1beta2).  <!-- In reverse chronological order -->  ## 20260924  - Published CMEK IAM principal retrieval and verification APIs for Premium instances on AWS and Alibaba Cloud.  ## 20260923  - Added APIs to get and update public connection settings for Premium and Essential V2 instances.  ## 20260428  - Initial release of the TiDB Cloud Premium API (v1beta2), including the following resources and endpoints:  * TiDB Cloud Premium instance   * [List TiDB Cloud Premium instances](#tag/TiDB-Instance/operation/TidbService_ListTidbs)   * [Create a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_CreateTidb)   * [Get a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetTidb)   * [Delete a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_DeleteTidb)   * [Update a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_UpdateTidb)   * [Reset the root password of a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_ResetRootPassword)   * [Get cloud provider information for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCloudProviderInfo)   * [Get the CA certificate download URL for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCaCertificateDownloadUrl)  * Backup   * [List backups for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_ListTidbBackups)   * [Delete a backup for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_DeleteTidbBackup)   * [Restore a TiDB Cloud Premium instance from a backup](#tag/Backup/operation/TidbService_RestoreTidb)   * [Get restore status for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_GetRestoreStatus)  * Region   * [List regions](#tag/Region/operation/RegionService_ListRegions)

API version: v1beta2
*/

// Code generated by OpenAPI Generator (https://openapi-generator.tech); DO NOT EDIT.

package nextgen

import (
	"encoding/json"
	"time"
)

// checks if the V1beta2CmekValidation type satisfies the MappedNullable interface at compile time
var _ MappedNullable = &V1beta2CmekValidation{}

// V1beta2CmekValidation struct for V1beta2CmekValidation
type V1beta2CmekValidation struct {
	// The ID of the validation.
	ValidationId *string `json:"validationId,omitempty"`
	// The region of the key, in the format of `{cloud_provider}-{region_code}`.
	RegionId *string `json:"regionId,omitempty"`
	// The validated key ARN.
	KmsKeyArn *string                     `json:"kmsKeyArn,omitempty"`
	State     *V1beta2CmekValidationState `json:"state,omitempty"`
	// The reason when the state is FAILED, including the KMS request ID when your cloud provider returned one.
	FailureMessage *string `json:"failureMessage,omitempty"`
	// The ID of the registered CMEK, set when a registration request succeeded.
	CustomerManagedEncryptionKeyId *string    `json:"customerManagedEncryptionKeyId,omitempty"`
	CreateTime                     *time.Time `json:"createTime,omitempty"`
	CompleteTime                   *time.Time `json:"completeTime,omitempty"`
	// Creating a cluster or enabling CMEK accepts this validation until this time.
	ExpireTime *time.Time `json:"expireTime,omitempty"`
	// The machine-readable failure, set when the state is FAILED.
	Failure              *V1beta2CmekValidationFailure `json:"failure,omitempty"`
	AdditionalProperties map[string]interface{}
}

type _V1beta2CmekValidation V1beta2CmekValidation

// NewV1beta2CmekValidation instantiates a new V1beta2CmekValidation object
// This constructor will assign default values to properties that have it defined,
// and makes sure properties required by API are set, but the set of arguments
// will change when the set of required properties is changed
func NewV1beta2CmekValidation() *V1beta2CmekValidation {
	this := V1beta2CmekValidation{}
	return &this
}

// NewV1beta2CmekValidationWithDefaults instantiates a new V1beta2CmekValidation object
// This constructor will only assign default values to properties that have it defined,
// but it doesn't guarantee that properties required by API are set
func NewV1beta2CmekValidationWithDefaults() *V1beta2CmekValidation {
	this := V1beta2CmekValidation{}
	return &this
}

// GetValidationId returns the ValidationId field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetValidationId() string {
	if o == nil || IsNil(o.ValidationId) {
		var ret string
		return ret
	}
	return *o.ValidationId
}

// GetValidationIdOk returns a tuple with the ValidationId field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetValidationIdOk() (*string, bool) {
	if o == nil || IsNil(o.ValidationId) {
		return nil, false
	}
	return o.ValidationId, true
}

// HasValidationId returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasValidationId() bool {
	if o != nil && !IsNil(o.ValidationId) {
		return true
	}

	return false
}

// SetValidationId gets a reference to the given string and assigns it to the ValidationId field.
func (o *V1beta2CmekValidation) SetValidationId(v string) {
	o.ValidationId = &v
}

// GetRegionId returns the RegionId field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetRegionId() string {
	if o == nil || IsNil(o.RegionId) {
		var ret string
		return ret
	}
	return *o.RegionId
}

// GetRegionIdOk returns a tuple with the RegionId field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetRegionIdOk() (*string, bool) {
	if o == nil || IsNil(o.RegionId) {
		return nil, false
	}
	return o.RegionId, true
}

// HasRegionId returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasRegionId() bool {
	if o != nil && !IsNil(o.RegionId) {
		return true
	}

	return false
}

// SetRegionId gets a reference to the given string and assigns it to the RegionId field.
func (o *V1beta2CmekValidation) SetRegionId(v string) {
	o.RegionId = &v
}

// GetKmsKeyArn returns the KmsKeyArn field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetKmsKeyArn() string {
	if o == nil || IsNil(o.KmsKeyArn) {
		var ret string
		return ret
	}
	return *o.KmsKeyArn
}

// GetKmsKeyArnOk returns a tuple with the KmsKeyArn field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetKmsKeyArnOk() (*string, bool) {
	if o == nil || IsNil(o.KmsKeyArn) {
		return nil, false
	}
	return o.KmsKeyArn, true
}

// HasKmsKeyArn returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasKmsKeyArn() bool {
	if o != nil && !IsNil(o.KmsKeyArn) {
		return true
	}

	return false
}

// SetKmsKeyArn gets a reference to the given string and assigns it to the KmsKeyArn field.
func (o *V1beta2CmekValidation) SetKmsKeyArn(v string) {
	o.KmsKeyArn = &v
}

// GetState returns the State field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetState() V1beta2CmekValidationState {
	if o == nil || IsNil(o.State) {
		var ret V1beta2CmekValidationState
		return ret
	}
	return *o.State
}

// GetStateOk returns a tuple with the State field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetStateOk() (*V1beta2CmekValidationState, bool) {
	if o == nil || IsNil(o.State) {
		return nil, false
	}
	return o.State, true
}

// HasState returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasState() bool {
	if o != nil && !IsNil(o.State) {
		return true
	}

	return false
}

// SetState gets a reference to the given V1beta2CmekValidationState and assigns it to the State field.
func (o *V1beta2CmekValidation) SetState(v V1beta2CmekValidationState) {
	o.State = &v
}

// GetFailureMessage returns the FailureMessage field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetFailureMessage() string {
	if o == nil || IsNil(o.FailureMessage) {
		var ret string
		return ret
	}
	return *o.FailureMessage
}

// GetFailureMessageOk returns a tuple with the FailureMessage field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetFailureMessageOk() (*string, bool) {
	if o == nil || IsNil(o.FailureMessage) {
		return nil, false
	}
	return o.FailureMessage, true
}

// HasFailureMessage returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasFailureMessage() bool {
	if o != nil && !IsNil(o.FailureMessage) {
		return true
	}

	return false
}

// SetFailureMessage gets a reference to the given string and assigns it to the FailureMessage field.
func (o *V1beta2CmekValidation) SetFailureMessage(v string) {
	o.FailureMessage = &v
}

// GetCustomerManagedEncryptionKeyId returns the CustomerManagedEncryptionKeyId field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetCustomerManagedEncryptionKeyId() string {
	if o == nil || IsNil(o.CustomerManagedEncryptionKeyId) {
		var ret string
		return ret
	}
	return *o.CustomerManagedEncryptionKeyId
}

// GetCustomerManagedEncryptionKeyIdOk returns a tuple with the CustomerManagedEncryptionKeyId field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetCustomerManagedEncryptionKeyIdOk() (*string, bool) {
	if o == nil || IsNil(o.CustomerManagedEncryptionKeyId) {
		return nil, false
	}
	return o.CustomerManagedEncryptionKeyId, true
}

// HasCustomerManagedEncryptionKeyId returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasCustomerManagedEncryptionKeyId() bool {
	if o != nil && !IsNil(o.CustomerManagedEncryptionKeyId) {
		return true
	}

	return false
}

// SetCustomerManagedEncryptionKeyId gets a reference to the given string and assigns it to the CustomerManagedEncryptionKeyId field.
func (o *V1beta2CmekValidation) SetCustomerManagedEncryptionKeyId(v string) {
	o.CustomerManagedEncryptionKeyId = &v
}

// GetCreateTime returns the CreateTime field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetCreateTime() time.Time {
	if o == nil || IsNil(o.CreateTime) {
		var ret time.Time
		return ret
	}
	return *o.CreateTime
}

// GetCreateTimeOk returns a tuple with the CreateTime field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetCreateTimeOk() (*time.Time, bool) {
	if o == nil || IsNil(o.CreateTime) {
		return nil, false
	}
	return o.CreateTime, true
}

// HasCreateTime returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasCreateTime() bool {
	if o != nil && !IsNil(o.CreateTime) {
		return true
	}

	return false
}

// SetCreateTime gets a reference to the given time.Time and assigns it to the CreateTime field.
func (o *V1beta2CmekValidation) SetCreateTime(v time.Time) {
	o.CreateTime = &v
}

// GetCompleteTime returns the CompleteTime field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetCompleteTime() time.Time {
	if o == nil || IsNil(o.CompleteTime) {
		var ret time.Time
		return ret
	}
	return *o.CompleteTime
}

// GetCompleteTimeOk returns a tuple with the CompleteTime field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetCompleteTimeOk() (*time.Time, bool) {
	if o == nil || IsNil(o.CompleteTime) {
		return nil, false
	}
	return o.CompleteTime, true
}

// HasCompleteTime returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasCompleteTime() bool {
	if o != nil && !IsNil(o.CompleteTime) {
		return true
	}

	return false
}

// SetCompleteTime gets a reference to the given time.Time and assigns it to the CompleteTime field.
func (o *V1beta2CmekValidation) SetCompleteTime(v time.Time) {
	o.CompleteTime = &v
}

// GetExpireTime returns the ExpireTime field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetExpireTime() time.Time {
	if o == nil || IsNil(o.ExpireTime) {
		var ret time.Time
		return ret
	}
	return *o.ExpireTime
}

// GetExpireTimeOk returns a tuple with the ExpireTime field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetExpireTimeOk() (*time.Time, bool) {
	if o == nil || IsNil(o.ExpireTime) {
		return nil, false
	}
	return o.ExpireTime, true
}

// HasExpireTime returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasExpireTime() bool {
	if o != nil && !IsNil(o.ExpireTime) {
		return true
	}

	return false
}

// SetExpireTime gets a reference to the given time.Time and assigns it to the ExpireTime field.
func (o *V1beta2CmekValidation) SetExpireTime(v time.Time) {
	o.ExpireTime = &v
}

// GetFailure returns the Failure field value if set, zero value otherwise.
func (o *V1beta2CmekValidation) GetFailure() V1beta2CmekValidationFailure {
	if o == nil || IsNil(o.Failure) {
		var ret V1beta2CmekValidationFailure
		return ret
	}
	return *o.Failure
}

// GetFailureOk returns a tuple with the Failure field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2CmekValidation) GetFailureOk() (*V1beta2CmekValidationFailure, bool) {
	if o == nil || IsNil(o.Failure) {
		return nil, false
	}
	return o.Failure, true
}

// HasFailure returns a boolean if a field has been set.
func (o *V1beta2CmekValidation) HasFailure() bool {
	if o != nil && !IsNil(o.Failure) {
		return true
	}

	return false
}

// SetFailure gets a reference to the given V1beta2CmekValidationFailure and assigns it to the Failure field.
func (o *V1beta2CmekValidation) SetFailure(v V1beta2CmekValidationFailure) {
	o.Failure = &v
}

func (o V1beta2CmekValidation) MarshalJSON() ([]byte, error) {
	toSerialize, err := o.ToMap()
	if err != nil {
		return []byte{}, err
	}
	return json.Marshal(toSerialize)
}

func (o V1beta2CmekValidation) ToMap() (map[string]interface{}, error) {
	toSerialize := map[string]interface{}{}
	if !IsNil(o.ValidationId) {
		toSerialize["validationId"] = o.ValidationId
	}
	if !IsNil(o.RegionId) {
		toSerialize["regionId"] = o.RegionId
	}
	if !IsNil(o.KmsKeyArn) {
		toSerialize["kmsKeyArn"] = o.KmsKeyArn
	}
	if !IsNil(o.State) {
		toSerialize["state"] = o.State
	}
	if !IsNil(o.FailureMessage) {
		toSerialize["failureMessage"] = o.FailureMessage
	}
	if !IsNil(o.CustomerManagedEncryptionKeyId) {
		toSerialize["customerManagedEncryptionKeyId"] = o.CustomerManagedEncryptionKeyId
	}
	if !IsNil(o.CreateTime) {
		toSerialize["createTime"] = o.CreateTime
	}
	if !IsNil(o.CompleteTime) {
		toSerialize["completeTime"] = o.CompleteTime
	}
	if !IsNil(o.ExpireTime) {
		toSerialize["expireTime"] = o.ExpireTime
	}
	if !IsNil(o.Failure) {
		toSerialize["failure"] = o.Failure
	}

	for key, value := range o.AdditionalProperties {
		toSerialize[key] = value
	}

	return toSerialize, nil
}

func (o *V1beta2CmekValidation) UnmarshalJSON(data []byte) (err error) {
	varV1beta2CmekValidation := _V1beta2CmekValidation{}

	err = json.Unmarshal(data, &varV1beta2CmekValidation)

	if err != nil {
		return err
	}

	*o = V1beta2CmekValidation(varV1beta2CmekValidation)

	additionalProperties := make(map[string]interface{})

	if err = json.Unmarshal(data, &additionalProperties); err == nil {
		delete(additionalProperties, "validationId")
		delete(additionalProperties, "regionId")
		delete(additionalProperties, "kmsKeyArn")
		delete(additionalProperties, "state")
		delete(additionalProperties, "failureMessage")
		delete(additionalProperties, "customerManagedEncryptionKeyId")
		delete(additionalProperties, "createTime")
		delete(additionalProperties, "completeTime")
		delete(additionalProperties, "expireTime")
		delete(additionalProperties, "failure")
		o.AdditionalProperties = additionalProperties
	}

	return err
}

type NullableV1beta2CmekValidation struct {
	value *V1beta2CmekValidation
	isSet bool
}

func (v NullableV1beta2CmekValidation) Get() *V1beta2CmekValidation {
	return v.value
}

func (v *NullableV1beta2CmekValidation) Set(val *V1beta2CmekValidation) {
	v.value = val
	v.isSet = true
}

func (v NullableV1beta2CmekValidation) IsSet() bool {
	return v.isSet
}

func (v *NullableV1beta2CmekValidation) Unset() {
	v.value = nil
	v.isSet = false
}

func NewNullableV1beta2CmekValidation(val *V1beta2CmekValidation) *NullableV1beta2CmekValidation {
	return &NullableV1beta2CmekValidation{value: val, isSet: true}
}

func (v NullableV1beta2CmekValidation) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.value)
}

func (v *NullableV1beta2CmekValidation) UnmarshalJSON(src []byte) error {
	v.isSet = true
	return json.Unmarshal(src, &v.value)
}
