package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yzw/aihub/common"
	"github.com/yzw/aihub/common/config"
	"github.com/yzw/aihub/common/ctxkey"
	"github.com/yzw/aihub/common/helper"
	"github.com/yzw/aihub/common/logger"
	"github.com/yzw/aihub/common/message"
	"github.com/yzw/aihub/middleware"
	"github.com/yzw/aihub/model"
	"github.com/yzw/aihub/monitor"
	"github.com/yzw/aihub/relay"
	"github.com/yzw/aihub/relay/adaptor/openai"
	"github.com/yzw/aihub/relay/channeltype"
	relaycontroller "github.com/yzw/aihub/relay/controller"
	"github.com/yzw/aihub/relay/meta"
	relaymodel "github.com/yzw/aihub/relay/model"
	"github.com/yzw/aihub/relay/relaymode"
)

func buildTestRequest(model string) *relaymodel.GeneralOpenAIRequest {
	if model == "" {
		model = "gpt-3.5-turbo"
	}
	testRequest := &relaymodel.GeneralOpenAIRequest{
		Model: model,
	}
	testMessage := relaymodel.Message{
		Role:    "user",
		Content: config.TestPrompt,
	}
	testRequest.Messages = append(testRequest.Messages, testMessage)
	return testRequest
}

func parseTestResponse(resp string) (*openai.TextResponse, string, error) {
	var response openai.TextResponse
	err := json.Unmarshal([]byte(resp), &response)
	if err != nil {
		return nil, "", err
	}
	if len(response.Choices) == 0 {
		return nil, "", errors.New("response has no choices")
	}
	stringContent, ok := response.Choices[0].Content.(string)
	if !ok {
		return nil, "", errors.New("response content is not string")
	}
	return &response, stringContent, nil
}

func testChannel(ctx context.Context, channel *model.Channel, request *relaymodel.GeneralOpenAIRequest) (responseMessage string, err error, openaiErr *relaymodel.Error) {
	startTime := time.Now()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = &http.Request{
		Method: "POST",
		URL:    &url.URL{Path: "/v1/chat/completions"},
		Body:   nil,
		Header: make(http.Header),
	}
	c.Request.Header.Set("Authorization", "Bearer "+channel.Key)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(ctxkey.Channel, channel.Type)
	c.Set(ctxkey.BaseURL, channel.GetBaseURL())
	cfg, _ := channel.LoadConfig()
	c.Set(ctxkey.Config, cfg)
	middleware.SetupContextForSelectedChannel(c, channel, "")
	meta := meta.GetByContext(c)
	apiType := channeltype.ToAPIType(channel.Type)
	adaptor := relay.GetAdaptor(apiType)
	if adaptor == nil {
		return "", fmt.Errorf("invalid api type: %d, adaptor is nil", apiType), nil
	}
	adaptor.Init(meta)
	modelName := request.Model
	modelMap := channel.GetModelMapping()
	if modelName == "" || !strings.Contains(channel.Models, modelName) {
		modelNames := strings.Split(channel.Models, ",")
		if len(modelNames) > 0 {
			modelName = modelNames[0]
		}
	}
	if modelMap != nil && modelMap[modelName] != "" {
		modelName = modelMap[modelName]
	}
	meta.OriginModelName, meta.ActualModelName = request.Model, modelName
	request.Model = modelName
	convertedRequest, err := adaptor.ConvertRequest(c, relaymode.ChatCompletions, request)
	if err != nil {
		return "", err, nil
	}
	jsonData, err := json.Marshal(convertedRequest)
	if err != nil {
		return "", err, nil
	}
	defer func() {
		logContent := fmt.Sprintf("渠道 %s 测试成功，响应：%s", channel.Name, responseMessage)
		if err != nil || openaiErr != nil {
			errorMessage := ""
			if err != nil {
				errorMessage = err.Error()
			} else {
				errorMessage = openaiErr.Message
			}
			logContent = fmt.Sprintf("渠道 %s 测试失败，错误：%s", channel.Name, errorMessage)
		}
		go model.RecordTestLog(ctx, &model.Log{
			ChannelId:   channel.Id,
			ModelName:   modelName,
			Content:     logContent,
			ElapsedTime: helper.CalcElapsedTime(startTime),
		})
	}()
	logger.SysLog(string(jsonData))
	requestBody := bytes.NewBuffer(jsonData)
	c.Request.Body = io.NopCloser(requestBody)
	resp, err := adaptor.DoRequest(c, meta, requestBody)
	if err != nil {
		return "", err, nil
	}
	if resp != nil && resp.StatusCode != http.StatusOK {
		err := relaycontroller.RelayErrorHandler(resp)
		errorMessage := err.Error.Message
		if errorMessage != "" {
			errorMessage = ", error message: " + errorMessage
		}
		return "", fmt.Errorf("http status code: %d%s", resp.StatusCode, errorMessage), &err.Error
	}
	usage, respErr := adaptor.DoResponse(c, resp, meta)
	if respErr != nil {
		return "", fmt.Errorf("%s", respErr.Error.Message), &respErr.Error
	}
	if usage == nil {
		return "", errors.New("usage is nil"), nil
	}
	rawResponse := w.Body.String()
	_, responseMessage, err = parseTestResponse(rawResponse)
	if err != nil {
		logger.SysError(fmt.Sprintf("failed to parse error: %s, \nresponse: %s", err.Error(), rawResponse))
		return "", err, nil
	}
	result := w.Result()
	// print result.Body
	respBody, err := io.ReadAll(result.Body)
	if err != nil {
		return "", err, nil
	}
	logger.SysLog(fmt.Sprintf("testing channel #%d, response: \n%s", channel.Id, string(respBody)))
	return responseMessage, nil, nil
}

func TestChannel(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	modelName := c.Query("model")
	testRequest := buildTestRequest(modelName)
	tik := time.Now()
	responseMessage, err, _ := testChannel(ctx, channel, testRequest)
	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	if err != nil {
		milliseconds = 0
	}
	go channel.UpdateResponseTime(milliseconds)
	consumedTime := float64(milliseconds) / 1000.0
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success":   false,
			"message":   err.Error(),
			"time":      consumedTime,
			"modelName": modelName,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"message":   responseMessage,
		"time":      consumedTime,
		"modelName": modelName,
	})
	return
}

var testAllChannelsLock sync.Mutex
var testAllChannelsRunning bool = false

func testChannels(ctx context.Context, notify bool, scope string) error {
	if config.RootUserEmail == "" {
		config.RootUserEmail = model.GetRootUserEmail()
	}
	testAllChannelsLock.Lock()
	if testAllChannelsRunning {
		testAllChannelsLock.Unlock()
		return errors.New("测试已在运行中")
	}
	testAllChannelsRunning = true
	testAllChannelsLock.Unlock()
	channels, err := model.GetAllChannels(0, 0, scope)
	if err != nil {
		return err
	}
	var disableThreshold = int64(config.ChannelDisableThreshold * 1000)
	if disableThreshold == 0 {
		disableThreshold = 10000000 // a impossible value
	}
	go func() {
		for _, channel := range channels {
			isChannelEnabled := channel.Status == model.ChannelStatusEnabled
			tik := time.Now()
			testRequest := buildTestRequest("")
			_, err, openaiErr := testChannel(ctx, channel, testRequest)
			tok := time.Now()
			milliseconds := tok.Sub(tik).Milliseconds()
			if isChannelEnabled && milliseconds > disableThreshold {
				err = fmt.Errorf("响应时间 %.2fs 超过阈值 %.2fs", float64(milliseconds)/1000.0, float64(disableThreshold)/1000.0)
				if config.AutomaticDisableChannelEnabled {
					monitor.DisableChannel(channel.Id, channel.Name, err.Error())
				} else {
					_ = message.Notify(message.ByAll, fmt.Sprintf("渠道 %s （%d）测试超时", channel.Name, channel.Id), "", err.Error())
				}
			}
			if isChannelEnabled && monitor.ShouldDisableChannel(openaiErr, -1) {
				monitor.DisableChannel(channel.Id, channel.Name, err.Error())
			}
			if !isChannelEnabled && monitor.ShouldEnableChannel(err, openaiErr) {
				monitor.EnableChannel(channel.Id, channel.Name)
			}
			channel.UpdateResponseTime(milliseconds)
			time.Sleep(config.RequestInterval)
		}
		testAllChannelsLock.Lock()
		testAllChannelsRunning = false
		testAllChannelsLock.Unlock()
		if notify {
			err := message.Notify(message.ByAll, "渠道测试完成", "", "渠道测试完成，如果没有收到禁用通知，说明所有渠道都正常")
			if err != nil {
				logger.SysError(fmt.Sprintf("failed to send email: %s", err.Error()))
			}
		}
	}()
	return nil
}

func TestChannels(c *gin.Context) {
	ctx := c.Request.Context()
	scope := c.Query("scope")
	if scope == "" {
		scope = "all"
	}
	err := testChannels(ctx, true, scope)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func AutomaticallyTestChannels(frequency int) {
	ctx := context.Background()
	for {
		time.Sleep(time.Duration(frequency) * time.Minute)
		logger.SysLog("testing all channels")
		_ = testChannels(ctx, false, "all")
		logger.SysLog("channel test finished")
	}
}

// TestChannelChat 是用于"渠道测试 Playground"的流式 / 非流式聊天端点。
//
// 它接收标准 OpenAI Chat 请求 {model, messages, stream}，强制路由到指定渠道（绕过 distributor 的
// group/model 选择和正式 quota 扣减），调用渠道 adaptor 后把上游响应（SSE 或 JSON）直接透传给客户端。
// 仅记录一条测试日志（不写入正式 Log，不计入用户配额）。
func TestChannelChat(c *gin.Context) {
	ctx := c.Request.Context()
	startTime := time.Now()

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的渠道 ID: " + err.Error(),
		})
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "渠道不存在: " + err.Error(),
		})
		return
	}
	if channel.Status != model.ChannelStatusEnabled {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("渠道 %s 已被禁用", channel.Name),
		})
		return
	}

	// 解析请求体
	var req relaymodel.GeneralOpenAIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}
	if len(req.Messages) == 0 {
		req.Messages = []relaymodel.Message{{Role: "user", Content: config.TestPrompt}}
	}

	// model 回退：若请求 model 不在渠道支持列表，取第一个支持模型（复用 testChannel 逻辑）
	modelName := req.Model
	modelMap := channel.GetModelMapping()
	if modelName == "" || !strings.Contains(channel.Models, modelName) {
		modelNames := strings.Split(channel.Models, ",")
		if len(modelNames) > 0 {
			modelName = strings.TrimSpace(modelNames[0])
		}
	}
	mappedModel := modelName
	if modelMap != nil && modelMap[modelName] != "" {
		mappedModel = modelMap[modelName]
	}
	req.Model = mappedModel

	// 重建 Request：用真实的 /v1/chat/completions 路径，让 meta.Mode 解析为 ChatCompletions，
	// 同时让 adaptor 可以拿到 c.Request.Body 进行 ConvertRequest / DoRequest。
	jsonBody, err := json.Marshal(&req)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "marshal request 失败: " + err.Error(),
		})
		return
	}
	c.Request.URL = &url.URL{Path: "/v1/chat/completions"}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(ctxkey.KeyRequestBody, jsonBody)

	// 强制指定渠道（不走 distributor）：写入 SpecificChannelId 与渠道上下文键
	c.Set(ctxkey.SpecificChannelId, strconv.Itoa(channel.Id))
	middleware.SetupContextForSelectedChannel(c, channel, mappedModel)
	c.Set(ctxkey.OriginalModel, mappedModel)
	c.Set(ctxkey.RequestModel, mappedModel)

	relayMeta := meta.GetByContext(c)
	relayMeta.IsStream = req.Stream
	relayMeta.OriginModelName = req.Model
	relayMeta.ActualModelName = mappedModel

	apiType := channeltype.ToAPIType(channel.Type)
	adaptor := relay.GetAdaptor(apiType)
	if adaptor == nil {
		writeTestFailure(c, channel, mappedModel, startTime, fmt.Errorf("invalid api type: %d, adaptor is nil", apiType), req.Stream)
		return
	}
	adaptor.Init(relayMeta)

	// 让 adaptor 转换请求（不同 channel 可能要把 OpenAI 格式转成自家协议）
	convertedRequest, err := adaptor.ConvertRequest(c, relaymode.ChatCompletions, &req)
	if err != nil {
		writeTestFailure(c, channel, mappedModel, startTime, fmt.Errorf("convert request 失败: %s", err.Error()), req.Stream)
		return
	}
	convertedJSON, err := json.Marshal(convertedRequest)
	if err != nil {
		writeTestFailure(c, channel, mappedModel, startTime, fmt.Errorf("marshal converted request 失败: %s", err.Error()), req.Stream)
		return
	}

	// 流式请求需要在 DoResponse 之前设置 SSE Header
	if req.Stream {
		common.SetEventStreamHeaders(c)
	}

	resp, err := adaptor.DoRequest(c, relayMeta, bytes.NewBuffer(convertedJSON))
	if err != nil {
		writeTestFailure(c, channel, mappedModel, startTime, fmt.Errorf("请求上游失败: %s", err.Error()), req.Stream)
		return
	}

	// 上游错误透传：直接读取 body 写回（保持原 status code 与 body）
	if resp != nil && resp.StatusCode != http.StatusOK {
		bizErr := relaycontroller.RelayErrorHandler(resp)
		errMsg := bizErr.Error.Message
		go model.RecordTestLog(ctx, &model.Log{
			ChannelId:   channel.Id,
			ModelName:   mappedModel,
			Content:     fmt.Sprintf("渠道 %s 流式测试失败（上游 %d）：%s", channel.Name, resp.StatusCode, errMsg),
			ElapsedTime: helper.CalcElapsedTime(startTime),
		})
		if req.Stream {
			// SSE Header 已发送，把错误用 data 帧透出，便于前端展示
			payload, _ := json.Marshal(gin.H{"error": bizErr.Error})
			_, _ = c.Writer.Write([]byte("data: " + string(payload) + "\n\n"))
			c.Writer.Flush()
		} else {
			c.JSON(bizErr.StatusCode, gin.H{"error": bizErr.Error})
		}
		return
	}

	// 由 adaptor 处理响应（流式自动 SSE 透传到 c.Writer；非流式写 JSON 到 c.Writer）
	_, respErr := adaptor.DoResponse(c, resp, relayMeta)
	if respErr != nil {
		errMsg := respErr.Error.Message
		go model.RecordTestLog(ctx, &model.Log{
			ChannelId:   channel.Id,
			ModelName:   mappedModel,
			Content:     fmt.Sprintf("渠道 %s 流式测试失败：%s", channel.Name, errMsg),
			ElapsedTime: helper.CalcElapsedTime(startTime),
		})
		// 流式场景 SSE Header 已发送，不能再 JSON 响应；非流式可以
		if !req.Stream {
			c.JSON(respErr.StatusCode, gin.H{"error": respErr.Error})
		}
		return
	}

	go model.RecordTestLog(ctx, &model.Log{
		ChannelId:   channel.Id,
		ModelName:   mappedModel,
		Content:     fmt.Sprintf("渠道 %s 测试成功（stream=%v）", channel.Name, req.Stream),
		ElapsedTime: helper.CalcElapsedTime(startTime),
	})
}

func writeTestFailure(c *gin.Context, channel *model.Channel, modelName string, startTime time.Time, err error, isStream bool) {
	go model.RecordTestLog(c.Request.Context(), &model.Log{
		ChannelId:   channel.Id,
		ModelName:   modelName,
		Content:     fmt.Sprintf("渠道 %s 测试失败：%s", channel.Name, err.Error()),
		ElapsedTime: helper.CalcElapsedTime(startTime),
	})
	if isStream && c.Writer.Written() {
		// 已发出 SSE Header，错误以 data 帧透出
		payload, _ := json.Marshal(gin.H{"error": gin.H{"message": err.Error(), "type": "channel_test_error"}})
		_, _ = c.Writer.Write([]byte("data: " + string(payload) + "\n\n"))
		c.Writer.Flush()
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": err.Error(),
	})
}
