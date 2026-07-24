package ocr

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tencentocr "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ocr/v20181119"
)

type TencentClient interface {
	GeneralBasicOCR(ctx context.Context, imageBase64 string) ([]string, error)
}

type TencentRecognizer struct {
	client TencentClient
}

func NewTencentRecognizer() TencentRecognizer {
	return TencentRecognizer{}
}

func NewTencentRecognizerWithClient(client TencentClient) TencentRecognizer {
	return TencentRecognizer{client: client}
}

func (r TencentRecognizer) Recognize(ctx context.Context, args application.RecognizeImageArgs) ([]string, error) {
	if err := args.Config.Validate(); err != nil {
		return nil, err
	}
	imageBase64 := base64.StdEncoding.EncodeToString(args.Image.Bytes)
	client := r.client
	if client == nil {
		client = liveTencentClient{config: args.Config}
	}
	lines, err := client.GeneralBasicOCR(ctx, imageBase64)
	if err != nil {
		return nil, fmt.Errorf("tencent ocr: %w", err)
	}
	return lines, nil
}

type liveTencentClient struct {
	config domain.OCRConfig
}

func (c liveTencentClient) GeneralBasicOCR(ctx context.Context, imageBase64 string) ([]string, error) {
	credential := common.NewCredential(c.config.SecretID, c.config.SecretKey)
	clientProfile := profile.NewClientProfile()
	clientProfile.HttpProfile.Endpoint = "ocr.tencentcloudapi.com"
	client, err := tencentocr.NewClient(credential, c.config.NormalizedRegion(), clientProfile)
	if err != nil {
		return nil, err
	}
	request := tencentocr.NewGeneralBasicOCRRequest()
	request.ImageBase64 = common.StringPtr(imageBase64)
	response, err := client.GeneralBasicOCRWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	if response == nil || response.Response == nil {
		return nil, errors.New("tencent ocr: empty response")
	}
	lines := make([]string, 0, len(response.Response.TextDetections))
	for _, detection := range response.Response.TextDetections {
		if detection != nil && detection.DetectedText != nil && *detection.DetectedText != "" {
			lines = append(lines, *detection.DetectedText)
		}
	}
	return lines, nil
}
