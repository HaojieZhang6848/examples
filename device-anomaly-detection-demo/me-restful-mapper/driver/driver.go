package driver

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/kubeedge/mapper-framework/pkg/common"
	externalanomalydetectorpb "github.com/kubeedge/me-restful-mapper/api/externalanomalydetectorpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/klog/v2"
)

func NewClient(protocol ProtocolConfig) (*CustomizedClient, error) {
	profilingOnce.Do(startProfilingTicker)
	client := &CustomizedClient{
		ProtocolConfig: protocol,
		deviceMutex:    sync.Mutex{},
	}
	return client, nil
}

func (c *CustomizedClient) InitDevice() error {
	klog.Infof("Init Device for url http://%s:%d%s", c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url)
	return nil
}

func (c *CustomizedClient) GetDeviceData(visitor *VisitorConfig) (interface{}, error) {
	ret, err := GetDeviceValue(c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url)
	if err != nil {
		klog.Errorf("GetDeviceData failed for http://%s:%d%s, error: %v", c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url, err)
		return nil, nil
	}
	klog.V(4).Infof("GetDeviceData success for http://%s:%d%s, data: %s", c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url, ret)
	return ret, nil
}

func (c *CustomizedClient) DeviceDataWrite(visitor *VisitorConfig, deviceMethodName string, propertyName string, data interface{}) error {
	return nil
}

func (c *CustomizedClient) SetDeviceData(data interface{}, visitor *VisitorConfig) error {
	err := SetDeviceValue(c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url, data.(string))
	if err != nil {
		klog.Errorf("DeviceDataWrite failed for http://%s:%d%s, error: %v", c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url, err)
		return nil
	}
	klog.V(4).Infof("DeviceDataWrite success for http://%s:%d%s, data: %s", c.ProtocolConfig.ConfigData.Ip, c.ProtocolConfig.ConfigData.Port, c.ProtocolConfig.ConfigData.Url, data.(string))
	return nil
}

func (c *CustomizedClient) StopDevice() error {
	return nil
}

func (c *CustomizedClient) GetDeviceStates() (string, error) {
	return common.DeviceStatusOK, nil
}

var connectionManager = NewGRPCConnectionManager()

func (c *CustomizedClient) AnomalyDetectionProcess(req *AnomalyDetectionRequest) error {
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		profilingMutex.Lock()
		profilingData = append(profilingData, ProfileRecord{StartTime: start, Duration: duration})
		profilingMutex.Unlock()
	}()

	var config AnomalyDetectionConfig
	err := json.Unmarshal(req.AnomalyDetectionConfig, &config)
	if err != nil {
		klog.Errorf("AnomalyDetectionProcess unmarshal anomalyDetectionConfig failed, error: %v", err)
		return err
	}

	// Use connection manager to get or create a gRPC connection
	address := fmt.Sprintf("%s:%d", config.Host, config.Port)
	conn, err := connectionManager.GetConnection(address)
	if err != nil {
		klog.Errorf("Failed to get gRPC connection to %s, error: %v", address, err)
		return err
	}

	client := externalanomalydetectorpb.NewExternalAnomalyDetectorClient(conn)

	grpcRequest := &externalanomalydetectorpb.AnomalyRequest{
		Timestamp:     timestamppb.New(time.Now()),
		DeviceName:    config.DeviceName,
		Namespace:     config.Namespace,
		PropertyName:  config.PropertyName,
		PropertyValue: req.Data.(string),
	}

	// Call the gRPC service
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	response, err := client.DetectAnomaly(ctx, grpcRequest)
	if err != nil {
		klog.Errorf("Failed to call DetectAnomaly, error: %v", err)
		return err
	}

	if !response.Success {
		klog.Errorf("Anomaly detection failed, errorCode: %d, message: %s", response.ErrorCode, response.Message)
		return fmt.Errorf("anomaly detection failed: %s", response.Message)
	}

	klog.V(4).Infof("Anomaly detection succeeded, message: %s", response.Message)
	return nil
}

// Profiling code
type ProfileRecord struct {
	StartTime time.Time
	Duration  time.Duration
}

var (
	profilingData  []ProfileRecord
	profilingMutex sync.Mutex
	profilingOnce  sync.Once
)

func startProfilingTicker() {
	ticker := time.NewTicker(10 * time.Minute)
	go func() {
		for range ticker.C {
			flushProfilingData()
		}
	}()
}

func flushProfilingData() {
	profilingMutex.Lock()
	dataToWrite := profilingData
	profilingData = make([]ProfileRecord, 0)
	profilingMutex.Unlock()

	if len(dataToWrite) == 0 {
		return
	}

	dir := "/data/profiling"
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			klog.Errorf("Failed to create profiling dir: %v", err)
			return
		}
	}

	filename := fmt.Sprintf("%s/profile_%s.csv", dir, time.Now().Format("20060102_150405"))
	file, err := os.Create(filename)
	if err != nil {
		klog.Errorf("Failed to create profiling file: %v", err)
		return
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"StartTime", "Duration(ns)", "Duration(ms)"})
	for _, record := range dataToWrite {
		writer.Write([]string{
			record.StartTime.Format(time.RFC3339Nano),
			strconv.FormatInt(record.Duration.Nanoseconds(), 10),
			strconv.FormatFloat(float64(record.Duration.Nanoseconds())/1e6, 'f', 6, 64),
		})
	}
}
