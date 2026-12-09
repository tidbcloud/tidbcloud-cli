/*
TiDB Cloud Premium API

*TiDB Cloud API is in beta.*  This API manages [TiDB Cloud Premium](https://docs.pingcap.com/tidbcloud/select-cluster-tier/#tidb-cloud-premium) instances. For more information about TiDB Cloud API, see [TiDB Cloud API Overview](https://docs.pingcap.com/api/tidb-cloud-api-overview/).  The public connection setting endpoints also support TiDB Cloud Essential V2 instances.  # Overview  The TiDB Cloud Premium API (v1beta2) provides [REST](https://en.wikipedia.org/wiki/REST) endpoints to manage TiDB Cloud Premium instances and related resources.  You can use this API to manage the following resources:  - **TiDB Cloud Premium instance**: manage the lifecycle and configuration of TiDB Cloud Premium instances, including passwords, CA certificates, and cloud provider information. - **Public connection setting**: enable or disable public connections and manage IP access lists for Premium and Essential V2 instances. - **Customer-managed encryption key**: retrieve the IAM principal and verify KMS access before creating a Premium instance on AWS or Alibaba Cloud. - **Backup**: manage backups for TiDB Cloud Premium instances, including backup-based restore. - **Region**: retrieve available regions for deploying TiDB Cloud Premium instances.  # Get Started  This guide helps you make your first API call to the TiDB Cloud Premium API. You will learn how to authenticate a request, build a request, and interpret the response.  1. Create a [TiDB Cloud account](https://tidbcloud.com/signup) if you do not already have one. 2. In the [TiDB Cloud console](https://tidbcloud.com/), go to **Organization** > **API Keys** and create an API key. For more information, see [API key management](#section/Authentication/API-key-management). 3. Make your first API call.   To get all TiDB Cloud Premium instances in your organization, run the following command in your terminal. Replace `YOUR_PUBLIC_KEY` and `YOUR_PRIVATE_KEY` with your own key values.   ```bash  curl --digest \\    --user 'YOUR_PUBLIC_KEY:YOUR_PRIVATE_KEY' \\    --request GET \\    --url 'https://cloud.tidbapi.com/v1beta2/tidbs' \\    --header 'Accept: application/json'  ```  4. The API returns a JSON list of your TiDB Cloud Premium instances. If none exist, the response contains an empty list.  # Authentication  The TiDB Cloud API supports [HTTP Digest Authentication](https://en.wikipedia.org/wiki/Digest_access_authentication) with API keys and OAuth Bearer tokens. OAuth clients send the token in the `Authorization: Bearer <token>` header. It protects your private key from being sent over the network. For more details about HTTP Digest Authentication, refer to the [IETF RFC](https://datatracker.ietf.org/doc/html/rfc7616).  ## API key overview  - The API key contains a public key and a private key, which act as the username and password required in the HTTP Digest Authentication. The private key only displays upon the key creation. - The API key belongs to your organization and acts as the `Organization Owner` role. You can check [permissions of owner](https://docs.pingcap.com/tidbcloud/manage-user-access#configure-member-roles). - You must provide the correct API key in every request. Otherwise, TiDB Cloud responds with a `401` error.  ## API key management  ### Create an API key  Only the **owner** of an organization can create an API key.  To create an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **Create API Key**. 4. Enter a description for your API key. 5. Configure the role and scope for the API key. For more information about the permissions of a role, see [User roles](https://docs.pingcap.com/tidbcloud/manage-user-access/#user-roles). 6. Click **Generate API Key**. Copy and save the public key and the private key. 7. Make sure that you have copied and saved the private key in a secure location. The private key only displays upon the creation. After leaving this page, you will not be able to get the full private key again. 8. Click **Done**.  ### View details of an API key  To view details of an API key, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. You can view the details of the API keys on the page.  ### Edit an API key  Only the **owner** of an organization can modify an API key.  To edit an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to change, and then click **Update Role**. 4. You can update the description and role of the API key. 5. Click **Update**.  ### Delete an API key  Only the **owner** of an organization can delete an API key.  To delete an API key in an organization, perform the following steps:  1. In the [TiDB Cloud console](https://tidbcloud.com), switch to your target organization using the combo box in the upper-left corner. 2. In the left navigation pane, click **Organization Settings** > **API Keys**. 3. On the **API Keys** page, click **...** in the API key row that you want to delete, and then click **Delete**. 4. Click **I understand, delete it.**  # API Changelog  This changelog lists all changes to the TiDB Cloud Premium API (v1beta2).  <!-- In reverse chronological order -->  ## 20260924  - Published CMEK IAM principal retrieval and verification APIs for Premium instances on AWS and Alibaba Cloud.  ## 20260923  - Added APIs to get and update public connection settings for Premium and Essential V2 instances.  ## 20260428  - Initial release of the TiDB Cloud Premium API (v1beta2), including the following resources and endpoints:  * TiDB Cloud Premium instance   * [List TiDB Cloud Premium instances](#tag/TiDB-Instance/operation/TidbService_ListTidbs)   * [Create a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_CreateTidb)   * [Get a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetTidb)   * [Delete a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_DeleteTidb)   * [Update a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_UpdateTidb)   * [Reset the root password of a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_ResetRootPassword)   * [Get cloud provider information for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCloudProviderInfo)   * [Get the CA certificate download URL for a TiDB Cloud Premium instance](#tag/TiDB-Instance/operation/TidbService_GetCaCertificateDownloadUrl)  * Backup   * [List backups for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_ListTidbBackups)   * [Delete a backup for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_DeleteTidbBackup)   * [Restore a TiDB Cloud Premium instance from a backup](#tag/Backup/operation/TidbService_RestoreTidb)   * [Get restore status for a TiDB Cloud Premium instance](#tag/Backup/operation/TidbService_GetRestoreStatus)  * Region   * [List regions](#tag/Region/operation/RegionService_ListRegions)

API version: v1beta2
*/

// Code generated by OpenAPI Generator (https://openapi-generator.tech); DO NOT EDIT.

package nextgen

import (
	"encoding/json"
	"fmt"
)

// checks if the V1beta2ValidateCmekRequest type satisfies the MappedNullable interface at compile time
var _ MappedNullable = &V1beta2ValidateCmekRequest{}

// V1beta2ValidateCmekRequest struct for V1beta2ValidateCmekRequest
type V1beta2ValidateCmekRequest struct {
	// The region where the CMEK is located, in the format of `{cloud_provider}-{region_code}`. For example, `aws-us-west-2`.
	RegionId    string                                 `json:"regionId"`
	ServicePlan V1beta1ServicePlan                     `json:"servicePlan"`
	AwsKms      *CustomerManagedEncryptionKeyAwsKms    `json:"awsKms,omitempty"`
	AliyunKms   *CustomerManagedEncryptionKeyAliyunKms `json:"aliyunKms,omitempty"`
	// The ID of an existing resource pool the key will be used in. Set it when the target pool already exists (creating a TiDB cluster in a selected pool, or enabling dual-layer data encryption on a cluster in that pool); the validation then runs under that pool's data-plane account. Omit it for a cluster that will get a new pool.
	ResourcePoolId       NullableString `json:"resourcePoolId,omitempty"`
	AdditionalProperties map[string]interface{}
}

type _V1beta2ValidateCmekRequest V1beta2ValidateCmekRequest

// NewV1beta2ValidateCmekRequest instantiates a new V1beta2ValidateCmekRequest object
// This constructor will assign default values to properties that have it defined,
// and makes sure properties required by API are set, but the set of arguments
// will change when the set of required properties is changed
func NewV1beta2ValidateCmekRequest(regionId string, servicePlan V1beta1ServicePlan) *V1beta2ValidateCmekRequest {
	this := V1beta2ValidateCmekRequest{}
	this.RegionId = regionId
	this.ServicePlan = servicePlan
	return &this
}

// NewV1beta2ValidateCmekRequestWithDefaults instantiates a new V1beta2ValidateCmekRequest object
// This constructor will only assign default values to properties that have it defined,
// but it doesn't guarantee that properties required by API are set
func NewV1beta2ValidateCmekRequestWithDefaults() *V1beta2ValidateCmekRequest {
	this := V1beta2ValidateCmekRequest{}
	return &this
}

// GetRegionId returns the RegionId field value
func (o *V1beta2ValidateCmekRequest) GetRegionId() string {
	if o == nil {
		var ret string
		return ret
	}

	return o.RegionId
}

// GetRegionIdOk returns a tuple with the RegionId field value
// and a boolean to check if the value has been set.
func (o *V1beta2ValidateCmekRequest) GetRegionIdOk() (*string, bool) {
	if o == nil {
		return nil, false
	}
	return &o.RegionId, true
}

// SetRegionId sets field value
func (o *V1beta2ValidateCmekRequest) SetRegionId(v string) {
	o.RegionId = v
}

// GetServicePlan returns the ServicePlan field value
func (o *V1beta2ValidateCmekRequest) GetServicePlan() V1beta1ServicePlan {
	if o == nil {
		var ret V1beta1ServicePlan
		return ret
	}

	return o.ServicePlan
}

// GetServicePlanOk returns a tuple with the ServicePlan field value
// and a boolean to check if the value has been set.
func (o *V1beta2ValidateCmekRequest) GetServicePlanOk() (*V1beta1ServicePlan, bool) {
	if o == nil {
		return nil, false
	}
	return &o.ServicePlan, true
}

// SetServicePlan sets field value
func (o *V1beta2ValidateCmekRequest) SetServicePlan(v V1beta1ServicePlan) {
	o.ServicePlan = v
}

// GetAwsKms returns the AwsKms field value if set, zero value otherwise.
func (o *V1beta2ValidateCmekRequest) GetAwsKms() CustomerManagedEncryptionKeyAwsKms {
	if o == nil || IsNil(o.AwsKms) {
		var ret CustomerManagedEncryptionKeyAwsKms
		return ret
	}
	return *o.AwsKms
}

// GetAwsKmsOk returns a tuple with the AwsKms field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2ValidateCmekRequest) GetAwsKmsOk() (*CustomerManagedEncryptionKeyAwsKms, bool) {
	if o == nil || IsNil(o.AwsKms) {
		return nil, false
	}
	return o.AwsKms, true
}

// HasAwsKms returns a boolean if a field has been set.
func (o *V1beta2ValidateCmekRequest) HasAwsKms() bool {
	if o != nil && !IsNil(o.AwsKms) {
		return true
	}

	return false
}

// SetAwsKms gets a reference to the given CustomerManagedEncryptionKeyAwsKms and assigns it to the AwsKms field.
func (o *V1beta2ValidateCmekRequest) SetAwsKms(v CustomerManagedEncryptionKeyAwsKms) {
	o.AwsKms = &v
}

// GetAliyunKms returns the AliyunKms field value if set, zero value otherwise.
func (o *V1beta2ValidateCmekRequest) GetAliyunKms() CustomerManagedEncryptionKeyAliyunKms {
	if o == nil || IsNil(o.AliyunKms) {
		var ret CustomerManagedEncryptionKeyAliyunKms
		return ret
	}
	return *o.AliyunKms
}

// GetAliyunKmsOk returns a tuple with the AliyunKms field value if set, nil otherwise
// and a boolean to check if the value has been set.
func (o *V1beta2ValidateCmekRequest) GetAliyunKmsOk() (*CustomerManagedEncryptionKeyAliyunKms, bool) {
	if o == nil || IsNil(o.AliyunKms) {
		return nil, false
	}
	return o.AliyunKms, true
}

// HasAliyunKms returns a boolean if a field has been set.
func (o *V1beta2ValidateCmekRequest) HasAliyunKms() bool {
	if o != nil && !IsNil(o.AliyunKms) {
		return true
	}

	return false
}

// SetAliyunKms gets a reference to the given CustomerManagedEncryptionKeyAliyunKms and assigns it to the AliyunKms field.
func (o *V1beta2ValidateCmekRequest) SetAliyunKms(v CustomerManagedEncryptionKeyAliyunKms) {
	o.AliyunKms = &v
}

// GetResourcePoolId returns the ResourcePoolId field value if set, zero value otherwise (both if not set or set to explicit null).
func (o *V1beta2ValidateCmekRequest) GetResourcePoolId() string {
	if o == nil || IsNil(o.ResourcePoolId.Get()) {
		var ret string
		return ret
	}
	return *o.ResourcePoolId.Get()
}

// GetResourcePoolIdOk returns a tuple with the ResourcePoolId field value if set, nil otherwise
// and a boolean to check if the value has been set.
// NOTE: If the value is an explicit nil, `nil, true` will be returned
func (o *V1beta2ValidateCmekRequest) GetResourcePoolIdOk() (*string, bool) {
	if o == nil {
		return nil, false
	}
	return o.ResourcePoolId.Get(), o.ResourcePoolId.IsSet()
}

// HasResourcePoolId returns a boolean if a field has been set.
func (o *V1beta2ValidateCmekRequest) HasResourcePoolId() bool {
	if o != nil && o.ResourcePoolId.IsSet() {
		return true
	}

	return false
}

// SetResourcePoolId gets a reference to the given NullableString and assigns it to the ResourcePoolId field.
func (o *V1beta2ValidateCmekRequest) SetResourcePoolId(v string) {
	o.ResourcePoolId.Set(&v)
}

// SetResourcePoolIdNil sets the value for ResourcePoolId to be an explicit nil
func (o *V1beta2ValidateCmekRequest) SetResourcePoolIdNil() {
	o.ResourcePoolId.Set(nil)
}

// UnsetResourcePoolId ensures that no value is present for ResourcePoolId, not even an explicit nil
func (o *V1beta2ValidateCmekRequest) UnsetResourcePoolId() {
	o.ResourcePoolId.Unset()
}

func (o V1beta2ValidateCmekRequest) MarshalJSON() ([]byte, error) {
	toSerialize, err := o.ToMap()
	if err != nil {
		return []byte{}, err
	}
	return json.Marshal(toSerialize)
}

func (o V1beta2ValidateCmekRequest) ToMap() (map[string]interface{}, error) {
	toSerialize := map[string]interface{}{}
	toSerialize["regionId"] = o.RegionId
	toSerialize["servicePlan"] = o.ServicePlan
	if !IsNil(o.AwsKms) {
		toSerialize["awsKms"] = o.AwsKms
	}
	if !IsNil(o.AliyunKms) {
		toSerialize["aliyunKms"] = o.AliyunKms
	}
	if o.ResourcePoolId.IsSet() {
		toSerialize["resourcePoolId"] = o.ResourcePoolId.Get()
	}

	for key, value := range o.AdditionalProperties {
		toSerialize[key] = value
	}

	return toSerialize, nil
}

func (o *V1beta2ValidateCmekRequest) UnmarshalJSON(data []byte) (err error) {
	// This validates that all required properties are included in the JSON object
	// by unmarshalling the object into a generic map with string keys and checking
	// that every required field exists as a key in the generic map.
	requiredProperties := []string{
		"regionId",
		"servicePlan",
	}

	allProperties := make(map[string]interface{})

	err = json.Unmarshal(data, &allProperties)

	if err != nil {
		return err
	}

	for _, requiredProperty := range requiredProperties {
		if _, exists := allProperties[requiredProperty]; !exists {
			return fmt.Errorf("no value given for required property %v", requiredProperty)
		}
	}

	varV1beta2ValidateCmekRequest := _V1beta2ValidateCmekRequest{}

	err = json.Unmarshal(data, &varV1beta2ValidateCmekRequest)

	if err != nil {
		return err
	}

	*o = V1beta2ValidateCmekRequest(varV1beta2ValidateCmekRequest)

	additionalProperties := make(map[string]interface{})

	if err = json.Unmarshal(data, &additionalProperties); err == nil {
		delete(additionalProperties, "regionId")
		delete(additionalProperties, "servicePlan")
		delete(additionalProperties, "awsKms")
		delete(additionalProperties, "aliyunKms")
		delete(additionalProperties, "resourcePoolId")
		o.AdditionalProperties = additionalProperties
	}

	return err
}

type NullableV1beta2ValidateCmekRequest struct {
	value *V1beta2ValidateCmekRequest
	isSet bool
}

func (v NullableV1beta2ValidateCmekRequest) Get() *V1beta2ValidateCmekRequest {
	return v.value
}

func (v *NullableV1beta2ValidateCmekRequest) Set(val *V1beta2ValidateCmekRequest) {
	v.value = val
	v.isSet = true
}

func (v NullableV1beta2ValidateCmekRequest) IsSet() bool {
	return v.isSet
}

func (v *NullableV1beta2ValidateCmekRequest) Unset() {
	v.value = nil
	v.isSet = false
}

func NewNullableV1beta2ValidateCmekRequest(val *V1beta2ValidateCmekRequest) *NullableV1beta2ValidateCmekRequest {
	return &NullableV1beta2ValidateCmekRequest{value: val, isSet: true}
}

func (v NullableV1beta2ValidateCmekRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.value)
}

func (v *NullableV1beta2ValidateCmekRequest) UnmarshalJSON(src []byte) error {
	v.isSet = true
	return json.Unmarshal(src, &v.value)
}
