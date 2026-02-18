import os
import sys

def generate_lights(n):
    # Set output directory to be relative to the script location
    script_dir = os.path.dirname(os.path.abspath(__file__))
    output_dir = os.path.join(script_dir, "generated")
    
    if not os.path.exists(output_dir):
        os.makedirs(output_dir)
        print(f"Created directory: {output_dir}")

    # Template content based on me-restful-mapper/devicecrds/light-1.yaml
    template = """apiVersion: devices.kubeedge.io/v1beta1
kind: Device
metadata:
  name: light-{i}
spec:
  deviceModelRef:
    name: light
  nodeName: hadoop2
  properties:
  - name: working_state
    collectCycle: 1000
    reportCycle: 1000
    reportToCloud: true
    pushMethod:
      anomalyDetection:
        host: external-anomaly-detector
        port: 6804
        deviceName: light-{i}
        namespace: default
        propertyName: working_state
  stateReport:
    reportToCloud: false
    reportCycle: 1000
  protocol:
    configData:
      url: /lights/light{i}
    protocolName: me-restful
"""

    for i in range(1, n + 1):
        content = template.format(i=i)
        filename = os.path.join(output_dir, f"light-{i}.yaml")
        with open(filename, "w", encoding='utf-8') as f:
            f.write(content)
        print(f"Generated {filename}")

if __name__ == "__main__":
    if len(sys.argv) != 2:
        print("Usage: python3 generate_lights.py <number_of_lights>")
        print("Example: python3 generate_lights.py 5")
        sys.exit(1)
    
    try:
        num_lights = int(sys.argv[1])
        if num_lights < 1:
            print("Please provide a number greater than 0.")
            sys.exit(1)
        generate_lights(num_lights)
        print(f"\nSuccessfully generated {num_lights} light configuration files in 'generated' directory.")
    except ValueError:
        print("Please provide a valid integer for the number of lights.")
        sys.exit(1)
